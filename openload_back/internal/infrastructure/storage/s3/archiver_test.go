package s3

import (
	"bytes"
	"context"
	"errors"
	"io"
	"sync"
	"testing"

	awss3 "github.com/aws/aws-sdk-go-v2/service/s3"
	s3types "github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domanalytics "openload-backend/internal/domain/analytics"
)

// fakeS3 is an in-memory implementation of s3API for unit tests.
// Per-key error maps (putErrOnKey, getErrOnKey) let individual keys fail while
// others succeed, enabling targeted second-call failure tests.
type fakeS3 struct {
	mu              sync.Mutex
	objects         map[string][]byte
	putErr          error
	getErr          error
	headErr         error
	deleteErr       error
	putErrOnKey     map[string]error
	getErrOnKey     map[string]error
	deleteErrOnKey  map[string]error
}

func newFakeS3() *fakeS3 {
	return &fakeS3{
		objects:        make(map[string][]byte),
		putErrOnKey:    make(map[string]error),
		getErrOnKey:    make(map[string]error),
		deleteErrOnKey: make(map[string]error),
	}
}

func (f *fakeS3) PutObject(_ context.Context, p *awss3.PutObjectInput, _ ...func(*awss3.Options)) (*awss3.PutObjectOutput, error) {
	if f.putErr != nil {
		return nil, f.putErr
	}
	if err := f.putErrOnKey[*p.Key]; err != nil {
		return nil, err
	}
	b, _ := io.ReadAll(p.Body)
	f.mu.Lock()
	f.objects[*p.Key] = b
	f.mu.Unlock()
	return &awss3.PutObjectOutput{}, nil
}

func (f *fakeS3) GetObject(_ context.Context, p *awss3.GetObjectInput, _ ...func(*awss3.Options)) (*awss3.GetObjectOutput, error) {
	if f.getErr != nil {
		return nil, f.getErr
	}
	if err := f.getErrOnKey[*p.Key]; err != nil {
		return nil, err
	}
	f.mu.Lock()
	b, ok := f.objects[*p.Key]
	f.mu.Unlock()
	if !ok {
		return nil, &s3types.NoSuchKey{}
	}
	return &awss3.GetObjectOutput{Body: io.NopCloser(bytes.NewReader(b))}, nil
}

func (f *fakeS3) HeadObject(_ context.Context, p *awss3.HeadObjectInput, _ ...func(*awss3.Options)) (*awss3.HeadObjectOutput, error) {
	if f.headErr != nil {
		return nil, f.headErr
	}
	f.mu.Lock()
	_, ok := f.objects[*p.Key]
	f.mu.Unlock()
	if !ok {
		return nil, &s3types.NotFound{}
	}
	return &awss3.HeadObjectOutput{}, nil
}

func (f *fakeS3) DeleteObject(_ context.Context, p *awss3.DeleteObjectInput, _ ...func(*awss3.Options)) (*awss3.DeleteObjectOutput, error) {
	if f.deleteErr != nil {
		return nil, f.deleteErr
	}
	if err := f.deleteErrOnKey[*p.Key]; err != nil {
		return nil, err
	}
	f.mu.Lock()
	delete(f.objects, *p.Key)
	f.mu.Unlock()
	return &awss3.DeleteObjectOutput{}, nil
}

func newTestArchiver(fake *fakeS3) *Archiver {
	return &Archiver{client: fake, bucket: "test-bucket"}
}

// ---- Archive -----------------------------------------------------------------

func TestArchiver_Archive_StoresObjects(t *testing.T) {
	t.Parallel()
	fake := newFakeS3()
	a := newTestArchiver(fake)

	history := []domanalytics.HistoryData{{UserCount: 10, Timestamp: 1}}
	events := []domanalytics.ErrorEvent{{RunID: "run_1", StatusCode: 500}}

	require.NoError(t, a.Archive(context.Background(), "run_1", history, events))

	fake.mu.Lock()
	_, hasHistory := fake.objects["runs/run_1/history.ndjson.gz"]
	_, hasErrors := fake.objects["runs/run_1/errors.ndjson.gz"]
	fake.mu.Unlock()

	assert.True(t, hasHistory)
	assert.True(t, hasErrors)
}

func TestArchiver_Archive_EmptySlices(t *testing.T) {
	t.Parallel()
	fake := newFakeS3()
	a := newTestArchiver(fake)

	require.NoError(t, a.Archive(context.Background(), "run_empty", nil, nil))
}

func TestArchiver_Archive_PutHistoryFails(t *testing.T) {
	t.Parallel()
	fake := newFakeS3()
	fake.putErr = errors.New("s3 write error")
	a := newTestArchiver(fake)

	err := a.Archive(context.Background(), "run_1", nil, nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "run_1")
}

// ---- Restore -----------------------------------------------------------------

func TestArchiver_Restore_RoundTrip(t *testing.T) {
	t.Parallel()
	fake := newFakeS3()
	a := newTestArchiver(fake)

	history := []domanalytics.HistoryData{
		{UserCount: 5, Timestamp: 100, ReqPerSec: 1.5},
		{UserCount: 10, Timestamp: 200, ReqPerSec: 3.0},
	}
	events := []domanalytics.ErrorEvent{
		{RunID: "run_2", StatusCode: 503, RoutePath: "/api/users"},
	}

	require.NoError(t, a.Archive(context.Background(), "run_2", history, events))

	gotHistory, gotEvents, err := a.Restore(context.Background(), "run_2")
	require.NoError(t, err)
	require.Len(t, gotHistory, 2)
	require.Len(t, gotEvents, 1)
	assert.Equal(t, 5, gotHistory[0].UserCount)
	assert.Equal(t, 200, gotHistory[1].Timestamp)
	assert.Equal(t, 503, gotEvents[0].StatusCode)
}

func TestArchiver_Restore_EmptySlices_RoundTrip(t *testing.T) {
	t.Parallel()
	fake := newFakeS3()
	a := newTestArchiver(fake)

	require.NoError(t, a.Archive(context.Background(), "run_3", nil, nil))

	gotHistory, gotEvents, err := a.Restore(context.Background(), "run_3")
	require.NoError(t, err)
	assert.Empty(t, gotHistory)
	assert.Empty(t, gotEvents)
}

func TestArchiver_Restore_GetObjectFails(t *testing.T) {
	t.Parallel()
	fake := newFakeS3()
	fake.getErr = errors.New("s3 read error")
	a := newTestArchiver(fake)

	_, _, err := a.Restore(context.Background(), "run_x")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "run_x")
}

// ---- Exists ------------------------------------------------------------------

func TestArchiver_Exists_AfterArchive_ReturnsTrue(t *testing.T) {
	t.Parallel()
	fake := newFakeS3()
	a := newTestArchiver(fake)

	require.NoError(t, a.Archive(context.Background(), "run_4", nil, nil))

	exists, err := a.Exists(context.Background(), "run_4")
	require.NoError(t, err)
	assert.True(t, exists)
}

func TestArchiver_Exists_MissingObject_ReturnsFalse(t *testing.T) {
	t.Parallel()
	fake := newFakeS3()
	a := newTestArchiver(fake)

	exists, err := a.Exists(context.Background(), "run_missing")
	require.NoError(t, err)
	assert.False(t, exists)
}

func TestArchiver_Exists_PartialArchive_ReturnsFalse(t *testing.T) {
	t.Parallel()
	fake := newFakeS3()
	a := newTestArchiver(fake)

	// Manually store only the history object (simulates a failed second PutObject).
	fake.mu.Lock()
	fake.objects["runs/run_partial/history.ndjson.gz"] = []byte("data")
	fake.mu.Unlock()

	exists, err := a.Exists(context.Background(), "run_partial")
	require.NoError(t, err)
	assert.False(t, exists, "partial archive (history only) must not report as complete")
}

func TestArchiver_Exists_HeadObjectError_PropagatesError(t *testing.T) {
	t.Parallel()
	fake := newFakeS3()
	fake.headErr = errors.New("network error")
	a := newTestArchiver(fake)

	_, err := a.Exists(context.Background(), "run_5")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "network error")
}

// ---- Delete ------------------------------------------------------------------

func TestArchiver_Delete_RemovesBothObjects(t *testing.T) {
	t.Parallel()
	fake := newFakeS3()
	a := newTestArchiver(fake)

	require.NoError(t, a.Archive(context.Background(), "run_d1", nil, nil))

	fake.mu.Lock()
	_, beforeH := fake.objects["runs/run_d1/history.ndjson.gz"]
	_, beforeE := fake.objects["runs/run_d1/errors.ndjson.gz"]
	fake.mu.Unlock()
	require.True(t, beforeH && beforeE, "precondition: both objects must exist after Archive")

	require.NoError(t, a.Delete(context.Background(), "run_d1"))

	fake.mu.Lock()
	_, afterH := fake.objects["runs/run_d1/history.ndjson.gz"]
	_, afterE := fake.objects["runs/run_d1/errors.ndjson.gz"]
	fake.mu.Unlock()
	assert.False(t, afterH, "history object must be deleted")
	assert.False(t, afterE, "errors object must be deleted")
}

func TestArchiver_Delete_MissingObjects_IsIdempotent(t *testing.T) {
	t.Parallel()
	fake := newFakeS3()
	a := newTestArchiver(fake)
	// Nothing was ever archived — delete should succeed silently.
	require.NoError(t, a.Delete(context.Background(), "run_never_archived"))
}

func TestArchiver_Delete_Error_PropagatesError(t *testing.T) {
	t.Parallel()
	fake := newFakeS3()
	fake.deleteErr = errors.New("permission denied")
	a := newTestArchiver(fake)

	err := a.Delete(context.Background(), "run_d2")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "run_d2")
}

// ---- isNotFound --------------------------------------------------------------

func TestIsNotFound_NotFoundType(t *testing.T) {
	t.Parallel()
	assert.True(t, isNotFound(&s3types.NotFound{}))
}

func TestIsNotFound_NoSuchKeyType(t *testing.T) {
	t.Parallel()
	assert.True(t, isNotFound(&s3types.NoSuchKey{}))
}

func TestIsNotFound_HTTP404(t *testing.T) {
	t.Parallel()
	assert.True(t, isNotFound(&fakeHTTPError{code: 404}))
}

func TestIsNotFound_HTTP500_ReturnsFalse(t *testing.T) {
	t.Parallel()
	assert.False(t, isNotFound(&fakeHTTPError{code: 500}))
}

func TestIsNotFound_GenericError_ReturnsFalse(t *testing.T) {
	t.Parallel()
	assert.False(t, isNotFound(errors.New("some other error")))
}

func TestArchiver_Archive_SecondPutFails(t *testing.T) {
	t.Parallel()
	fake := newFakeS3()
	fake.putErrOnKey["runs/run_6/errors.ndjson.gz"] = errors.New("quota exceeded")
	a := newTestArchiver(fake)

	err := a.Archive(context.Background(), "run_6", []domanalytics.HistoryData{{UserCount: 1}}, nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "run_6")

	// History object was written; errors object was not
	fake.mu.Lock()
	_, historyWritten := fake.objects["runs/run_6/history.ndjson.gz"]
	_, errorsWritten := fake.objects["runs/run_6/errors.ndjson.gz"]
	fake.mu.Unlock()
	assert.True(t, historyWritten)
	assert.False(t, errorsWritten)
}

func TestArchiver_Restore_SecondGetFails(t *testing.T) {
	t.Parallel()
	fake := newFakeS3()
	a := newTestArchiver(fake)

	// Archive successfully first so history object exists
	require.NoError(t, a.Archive(context.Background(), "run_7", []domanalytics.HistoryData{{UserCount: 1}}, nil))

	// Now inject an error for the errors object
	fake.getErrOnKey["runs/run_7/errors.ndjson.gz"] = errors.New("object corrupted")

	_, _, err := a.Restore(context.Background(), "run_7")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "run_7")
}

// TestGetGzNDJSON_EmptyBody exercises the io.EOF branch when the stored object
// contains no bytes (not a valid gzip stream).
func TestGetGzNDJSON_EmptyBody_ReturnsNil(t *testing.T) {
	t.Parallel()
	fake := newFakeS3()
	// Store a truly empty (non-gzip) body
	fake.mu.Lock()
	fake.objects["runs/empty/test.ndjson.gz"] = []byte{}
	fake.mu.Unlock()

	result, err := getGzNDJSON[domanalytics.HistoryData](
		context.Background(), fake, "test-bucket", "runs/empty/test.ndjson.gz",
	)
	require.NoError(t, err, "empty body should be treated as empty slice, not an error")
	assert.Nil(t, result)
}

// TestGetGzNDJSON_CorruptBody exercises the non-EOF error branch when stored
// bytes form an invalid gzip stream (not empty, but not valid gzip either).
func TestGetGzNDJSON_CorruptBody_ReturnsError(t *testing.T) {
	t.Parallel()
	fake := newFakeS3()
	fake.mu.Lock()
	fake.objects["runs/corrupt/test.ndjson.gz"] = []byte("this is not gzip data at all")
	fake.mu.Unlock()

	_, err := getGzNDJSON[domanalytics.HistoryData](
		context.Background(), fake, "test-bucket", "runs/corrupt/test.ndjson.gz",
	)
	require.Error(t, err)
}

// fakeHTTPError implements the private httpStatus interface used by isNotFound.
type fakeHTTPError struct{ code int }

func (e *fakeHTTPError) Error() string      { return "http error" }
func (e *fakeHTTPError) HTTPStatusCode() int { return e.code }
