package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"time"

	gcs "cloud.google.com/go/storage"
	"google.golang.org/api/iterator"
)

// GCS implements Provider with the native Google Cloud Storage client. On GKE
// credentials come from Workload Identity (no static keys); signed URLs are
// then produced through the IAM Credentials signBlob API, so the Google
// service account needs roles/iam.serviceAccountTokenCreator on itself.
type GCS struct {
	bucket *gcs.BucketHandle
	name   string
}

// NewGCS creates a client from Application Default Credentials.
func NewGCS(ctx context.Context, bucket string) (*GCS, error) {
	if bucket == "" {
		return nil, errors.New("storage: GCS bucket is required")
	}
	client, err := gcs.NewClient(ctx)
	if err != nil {
		return nil, fmt.Errorf("storage: gcs client: %w", err)
	}
	return &GCS{bucket: client.Bucket(bucket), name: bucket}, nil
}

func (g *GCS) Name() string { return "gcs" }

func (g *GCS) Put(ctx context.Context, key string, body io.Reader, _ int64, contentType string) error {
	w := g.bucket.Object(key).NewWriter(ctx)
	w.ContentType = contentType
	if _, err := io.Copy(w, body); err != nil {
		_ = w.Close()
		return fmt.Errorf("storage: gcs put %s: %w", key, err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("storage: gcs put %s: %w", key, err)
	}
	return nil
}

func (g *GCS) Get(ctx context.Context, key string) (io.ReadCloser, error) {
	r, err := g.bucket.Object(key).NewReader(ctx)
	if errors.Is(err, gcs.ErrObjectNotExist) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("storage: gcs get %s: %w", key, err)
	}
	return r, nil
}

func (g *GCS) Delete(ctx context.Context, key string) error {
	err := g.bucket.Object(key).Delete(ctx)
	if err != nil && !errors.Is(err, gcs.ErrObjectNotExist) {
		return fmt.Errorf("storage: gcs delete %s: %w", key, err)
	}
	return nil
}

func (g *GCS) DeletePrefix(ctx context.Context, prefix string) (int, error) {
	if prefix == "" {
		return 0, errors.New("storage: refusing to delete an empty prefix")
	}
	it := g.bucket.Objects(ctx, &gcs.Query{Prefix: prefix})
	n := 0
	for {
		attrs, err := it.Next()
		if errors.Is(err, iterator.Done) {
			return n, nil
		}
		if err != nil {
			return n, fmt.Errorf("storage: gcs list %s: %w", prefix, err)
		}
		if err := g.Delete(ctx, attrs.Name); err != nil {
			return n, err
		}
		n++
	}
}

func (g *GCS) SignedURL(_ context.Context, key string, ttl time.Duration, downloadName string) (string, error) {
	u, err := g.bucket.SignedURL(key, gcsSignedURLOptions(ttl, downloadName))
	if err != nil {
		return "", fmt.Errorf("storage: gcs sign %s: %w", key, err)
	}
	return u, nil
}

// gcsSignedURLOptions is a V4, GET-only signature valid for ttl (GCS caps V4
// at 7 days; Folio uses minutes).
func gcsSignedURLOptions(ttl time.Duration, downloadName string) *gcs.SignedURLOptions {
	opts := &gcs.SignedURLOptions{Scheme: gcs.SigningSchemeV4, Method: "GET", Expires: time.Now().Add(ttl)}
	if cd := contentDisposition(downloadName); cd != "" {
		opts.QueryParameters = url.Values{"response-content-disposition": {cd}}
	}
	return opts
}
