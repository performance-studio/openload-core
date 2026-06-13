package s3

import (
	"bytes"
	"compress/gzip"
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	appcfg "openload-backend/config"
	domanalytics "openload-backend/internal/domain/analytics"
)

// ---- New ---------------------------------------------------------------------

func TestNew_AWS_NoEndpoint(t *testing.T) {
	t.Parallel()
	a, err := New(appcfg.Config{
		S3Region:    "us-east-1",
		S3Bucket:    "my-bucket",
		S3AccessKey: "AKIAEXAMPLE",
		S3SecretKey: "secret",
	})
	require.NoError(t, err)
	require.NotNil(t, a)
	assert.Equal(t, "my-bucket", a.bucket)
	assert.NotNil(t, a.client)
}

func TestNew_CustomEndpoint_MinIO(t *testing.T) {
	t.Parallel()
	a, err := New(appcfg.Config{
		S3Endpoint:  "http://localhost:9000",
		S3Region:    "auto",
		S3Bucket:    "minio-bucket",
		S3AccessKey: "minioadmin",
		S3SecretKey: "minioadmin",
	})
	require.NoError(t, err)
	require.NotNil(t, a)
	assert.Equal(t, "minio-bucket", a.bucket)
	assert.NotNil(t, a.client)
}

// TestNew_ConfigLoadError covers New's error branch: a custom CA bundle that
// points at a missing file makes awsconfig.LoadDefaultConfig fail. Not parallel —
// it mutates process env (runs in the serial phase before parallel tests resume).
func TestNew_ConfigLoadError(t *testing.T) {
	t.Setenv("AWS_CA_BUNDLE", "/nonexistent/openload-test/ca-bundle.pem")
	a, err := New(appcfg.Config{
		S3Region:    "us-east-1",
		S3Bucket:    "b",
		S3AccessKey: "k",
		S3SecretKey: "s",
	})
	require.Error(t, err)
	assert.Nil(t, a)
	assert.Contains(t, err.Error(), "s3: load config")
}

// ---- putGzNDJSON encode error ------------------------------------------------

// unmarshalable contains a channel, which encoding/json cannot marshal, so
// json.Encoder.Encode fails — exercising putGzNDJSON's encode-error branch.
type unmarshalable struct {
	Ch chan int
}

func TestPutGzNDJSON_EncodeError(t *testing.T) {
	t.Parallel()
	fake := newFakeS3()
	err := putGzNDJSON(context.Background(), fake, "bucket", "key",
		[]unmarshalable{{Ch: make(chan int)}})
	require.Error(t, err)
}

// ---- getGzNDJSON decode error ------------------------------------------------

// A valid gzip stream whose decompressed payload is not valid JSON exercises the
// dec.Decode error branch of getGzNDJSON — distinct from the corrupt-gzip branch
// (where gzip.NewReader itself fails).
func TestGetGzNDJSON_ValidGzipInvalidJSON_ReturnsError(t *testing.T) {
	t.Parallel()
	fake := newFakeS3()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	_, _ = gz.Write([]byte("{ this is not valid json"))
	require.NoError(t, gz.Close())

	fake.mu.Lock()
	fake.objects["runs/badjson/test.ndjson.gz"] = buf.Bytes()
	fake.mu.Unlock()

	_, err := getGzNDJSON[domanalytics.HistoryData](
		context.Background(), fake, "test-bucket", "runs/badjson/test.ndjson.gz",
	)
	require.Error(t, err)
}
