// Package storage abstracts receipt / export object storage. Binaries never
// live in PostgreSQL; rows hold metadata and an object key.
//
// Keys are tenant-namespaced: workspaces/<workspace_id>/... (enforced for
// attachments by a CHECK constraint), which also makes GDPR erasure a prefix
// delete.
package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/google/uuid"
)

// ErrNotFound is returned when an object does not exist.
var ErrNotFound = errors.New("storage: object not found")

// Provider is implemented by S3 (MinIO / AWS / GCS interop), native GCS and
// the in-memory test store.
type Provider interface {
	Name() string
	// Put streams body to key. size may be -1 when unknown (multipart upload).
	Put(ctx context.Context, key string, body io.Reader, size int64, contentType string) error
	Get(ctx context.Context, key string) (io.ReadCloser, error)
	// Delete is idempotent: deleting a missing object is not an error.
	Delete(ctx context.Context, key string) error
	// DeletePrefix removes every object under prefix and returns the count.
	DeletePrefix(ctx context.Context, prefix string) (int, error)
	// SignedURL returns a short-lived GET URL. downloadName, when set, becomes
	// the Content-Disposition filename.
	SignedURL(ctx context.Context, key string, ttl time.Duration, downloadName string) (string, error)
}

// WorkspacePrefix is the key prefix owning all of a workspace's objects.
func WorkspacePrefix(workspaceID uuid.UUID) string {
	return fmt.Sprintf("workspaces/%s/", workspaceID)
}

// ReceiptKey is the key of an uploaded receipt page.
func ReceiptKey(workspaceID, attachmentID uuid.UUID, ext string) string {
	return fmt.Sprintf("%sreceipts/%s.%s", WorkspacePrefix(workspaceID), attachmentID, ext)
}

// ExportKey is the key of a GDPR export archive.
func ExportKey(workspaceID, jobID uuid.UUID) string {
	return fmt.Sprintf("%sexports/%s.zip", WorkspacePrefix(workspaceID), jobID)
}

func contentDisposition(name string) string {
	if name == "" {
		return ""
	}
	return fmt.Sprintf(`attachment; filename="%s"`, sanitizeFilename(name))
}

func sanitizeFilename(s string) string {
	out := make([]rune, 0, len(s))
	for _, r := range s {
		switch {
		case r == '"' || r == '\\' || r < 0x20 || r == 0x7f:
			out = append(out, '_')
		default:
			out = append(out, r)
		}
	}
	return string(out)
}
