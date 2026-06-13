package s3

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	s3types "github.com/aws/aws-sdk-go-v2/service/s3/types"

	appcfg "openload-backend/config"
	domanalytics "openload-backend/internal/domain/analytics"
)

// s3API is the subset of *s3.Client used by Archiver. Kept narrow so tests can
// inject an in-memory fake without pulling in a real AWS connection.
type s3API interface {
	PutObject(ctx context.Context, params *s3.PutObjectInput, optFns ...func(*s3.Options)) (*s3.PutObjectOutput, error)
	GetObject(ctx context.Context, params *s3.GetObjectInput, optFns ...func(*s3.Options)) (*s3.GetObjectOutput, error)
	HeadObject(ctx context.Context, params *s3.HeadObjectInput, optFns ...func(*s3.Options)) (*s3.HeadObjectOutput, error)
	DeleteObject(ctx context.Context, params *s3.DeleteObjectInput, optFns ...func(*s3.Options)) (*s3.DeleteObjectOutput, error)
}

// Archiver stores and retrieves per-run ClickHouse timeseries data in any
// S3-compatible object store (AWS S3, MinIO, Cloudflare R2, etc.).
//
// Object layout:
//
//	runs/{run_id}/history.ndjson.gz   — history_data rows
//	runs/{run_id}/errors.ndjson.gz    — error_events rows
//
// Both files are gzip-compressed NDJSON (one JSON object per line).
type Archiver struct {
	client s3API
	bucket string
}

// New creates an Archiver from the application config.
// S3Endpoint may be empty (AWS) or set to a custom URL (MinIO / R2).
func New(cfg appcfg.Config) (*Archiver, error) {
	awsCfg, err := awsconfig.LoadDefaultConfig(context.Background(),
		awsconfig.WithRegion(cfg.S3Region),
		awsconfig.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(
			cfg.S3AccessKey, cfg.S3SecretKey, "",
		)),
	)
	if err != nil {
		return nil, fmt.Errorf("s3: load config: %w", err)
	}

	opts := []func(*s3.Options){}
	if cfg.S3Endpoint != "" {
		endpoint := cfg.S3Endpoint
		opts = append(opts, func(o *s3.Options) {
			o.BaseEndpoint = aws.String(endpoint)
			o.UsePathStyle = true // required for MinIO and most non-AWS endpoints
		})
	}

	return &Archiver{
		client: s3.NewFromConfig(awsCfg, opts...),
		bucket: cfg.S3Bucket,
	}, nil
}

// Archive serialises history rows and error events to S3.
// If either upload fails the object store may be partially written; the caller
// must not delete the ClickHouse source data until this returns nil.
//
// Partial-upload invariant: if history.ndjson.gz succeeds but errors.ndjson.gz
// fails, the history object becomes an orphan. Exists() returns false (requires
// both files), so a subsequent RestoreRun reports "not found". The orphan is not
// automatically cleaned up; re-running Archive after resolving the underlying
// error overwrites it safely.
func (a *Archiver) Archive(ctx context.Context, runID string, history []domanalytics.HistoryData, events []domanalytics.ErrorEvent) error {
	if err := putGzNDJSON(ctx, a.client, a.bucket, a.key(runID, "history.ndjson.gz"), history); err != nil {
		return fmt.Errorf("s3 archive history for %s: %w", runID, err)
	}
	if err := putGzNDJSON(ctx, a.client, a.bucket, a.key(runID, "errors.ndjson.gz"), events); err != nil {
		return fmt.Errorf("s3 archive errors for %s: %w", runID, err)
	}
	return nil
}

// Restore retrieves history rows and error events from S3.
func (a *Archiver) Restore(ctx context.Context, runID string) ([]domanalytics.HistoryData, []domanalytics.ErrorEvent, error) {
	history, err := getGzNDJSON[domanalytics.HistoryData](ctx, a.client, a.bucket, a.key(runID, "history.ndjson.gz"))
	if err != nil {
		return nil, nil, fmt.Errorf("s3 restore history for %s: %w", runID, err)
	}
	events, err := getGzNDJSON[domanalytics.ErrorEvent](ctx, a.client, a.bucket, a.key(runID, "errors.ndjson.gz"))
	if err != nil {
		return nil, nil, fmt.Errorf("s3 restore errors for %s: %w", runID, err)
	}
	return history, events, nil
}

// Exists reports whether a complete archive for runID is present in S3.
// Both objects (history and errors) must exist; a partial upload returns false.
func (a *Archiver) Exists(ctx context.Context, runID string) (bool, error) {
	for _, file := range []string{"history.ndjson.gz", "errors.ndjson.gz"} {
		_, err := a.client.HeadObject(ctx, &s3.HeadObjectInput{
			Bucket: aws.String(a.bucket),
			Key:    aws.String(a.key(runID, file)),
		})
		if err != nil {
			if isNotFound(err) {
				return false, nil
			}
			return false, err
		}
	}
	return true, nil
}

// Delete permanently removes both archived objects for runID from S3.
// Idempotent: missing objects are not treated as errors (S3 DeleteObject is
// always 204 whether or not the key existed).
func (a *Archiver) Delete(ctx context.Context, runID string) error {
	for _, file := range []string{"history.ndjson.gz", "errors.ndjson.gz"} {
		_, err := a.client.DeleteObject(ctx, &s3.DeleteObjectInput{
			Bucket: aws.String(a.bucket),
			Key:    aws.String(a.key(runID, file)),
		})
		if err != nil && !isNotFound(err) {
			return fmt.Errorf("s3 delete %s for %s: %w", file, runID, err)
		}
	}
	return nil
}

func (a *Archiver) key(runID, file string) string {
	return "runs/" + runID + "/" + file
}

// isNotFound returns true for S3 404 / NoSuchKey errors.
func isNotFound(err error) bool {
	var notFound *s3types.NotFound
	var noSuchKey *s3types.NoSuchKey
	if errors.As(err, &notFound) || errors.As(err, &noSuchKey) {
		return true
	}
	// HeadObject returns a bare HTTP 404 without a structured body; detect via
	// the ResponseError interface that smithy-go wraps all HTTP responses in.
	type httpStatus interface{ HTTPStatusCode() int }
	var re httpStatus
	if errors.As(err, &re) && re.HTTPStatusCode() == 404 {
		return true
	}
	return false
}

// putGzNDJSON encodes items as gzip-compressed NDJSON and uploads to S3.
func putGzNDJSON[T any](ctx context.Context, client s3API, bucket, key string, items []T) error {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	enc := json.NewEncoder(gz)
	for i := range items {
		if err := enc.Encode(items[i]); err != nil {
			return err
		}
	}
	if err := gz.Close(); err != nil {
		return err
	}
	_, err := client.PutObject(ctx, &s3.PutObjectInput{
		Bucket:      aws.String(bucket),
		Key:         aws.String(key),
		Body:        bytes.NewReader(buf.Bytes()),
		ContentType: aws.String("application/gzip"),
	})
	return err
}

// getGzNDJSON downloads an S3 object and decodes it as gzip-compressed NDJSON.
func getGzNDJSON[T any](ctx context.Context, client s3API, bucket, key string) ([]T, error) {
	out, err := client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		return nil, err
	}
	defer func() { _ = out.Body.Close() }()

	gz, err := gzip.NewReader(out.Body)
	if err != nil {
		// Empty object (no error events) produces an empty gzip; treat as empty slice.
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			return nil, nil
		}
		return nil, err
	}
	defer func() { _ = gz.Close() }()

	var result []T
	dec := json.NewDecoder(gz)
	for dec.More() {
		var item T
		if err := dec.Decode(&item); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, nil
}
