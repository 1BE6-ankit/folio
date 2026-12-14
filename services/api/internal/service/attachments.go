package service

import (
	"bytes"
	"context"
	"errors"
	"path"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/folio/folio/services/api/internal/db/gen"
	"github.com/folio/folio/services/api/internal/httpx"
	"github.com/folio/folio/services/api/internal/media"
	"github.com/folio/folio/services/api/internal/storage"
)

// Upload is one file received in a multipart request.
type Upload struct {
	Filename string
	Data     []byte
}

// SignedURLDTO is a short-lived download link.
type SignedURLDTO struct {
	URL       string    `json:"url"`
	ExpiresAt time.Time `json:"expires_at"`
}

func mediaError(err error) error {
	switch {
	case errors.Is(err, media.ErrHEIC), errors.Is(err, media.ErrUnsupported):
		return httpx.Unsupported(err.Error())
	case errors.Is(err, media.ErrTooLarge):
		return httpx.TooLarge(err.Error())
	case errors.Is(err, media.ErrTooManyPx), errors.Is(err, media.ErrCorrupt):
		return httpx.ValidationErr(err.Error(), err)
	}
	return err
}

func cleanFilename(name string) *string {
	name = path.Base(strings.ReplaceAll(name, `\`, "/"))
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == "/" {
		return nil
	}
	for utf8.RuneCountInString(name) > 255 {
		r := []rune(name)
		name = string(r[:255])
	}
	return &name
}

// UploadAttachments compresses / validates each file, stores it and records
// it (optionally linked straight to billID, appended after existing pages).
// Every file is processed before anything is stored, so one bad file rejects
// the whole request.
func (s *Service) UploadAttachments(ctx context.Context, t Tenant, files []Upload, billID *uuid.UUID) ([]AttachmentDTO, error) {
	if len(files) == 0 {
		return nil, httpx.Validation("at least one file is required (multipart field \"file\")")
	}
	if len(files) > s.Cfg.MaxFilesPerUpload {
		return nil, httpx.Validation("too many files in one upload")
	}
	startPage := 0
	if billID != nil {
		if _, err := s.Q.GetBill(ctx, gen.GetBillParams{WorkspaceID: t.WorkspaceID, ID: *billID}); err != nil {
			return nil, mapDBError(err, "bill")
		}
		existing, err := s.Q.ListAttachmentsForBills(ctx, gen.ListAttachmentsForBillsParams{WorkspaceID: t.WorkspaceID, BillIds: []uuid.UUID{*billID}})
		if err != nil {
			return nil, err
		}
		startPage = len(existing)
	}
	results := make([]media.Result, len(files))
	for i, f := range files {
		res, err := s.Media.Process(ctx, f.Data)
		if err != nil {
			return nil, mediaError(err)
		}
		results[i] = res
	}
	out := make([]AttachmentDTO, 0, len(files))
	for i, res := range results {
		id := uuid.New()
		key := storage.ReceiptKey(t.WorkspaceID, id, res.Ext)
		if err := s.Store.Put(ctx, key, bytes.NewReader(res.Data), int64(len(res.Data)), res.ContentType); err != nil {
			return nil, httpx.Upstream("storage_unavailable", "could not store the file", err)
		}
		p := gen.CreateAttachmentParams{ID: id, WorkspaceID: t.WorkspaceID, BillID: billID, ObjectKey: key,
			OriginalFilename: cleanFilename(files[i].Filename), ContentType: res.ContentType, SizeBytes: int64(len(res.Data)),
			PageOrder: int32(startPage + i), CreatedBy: &t.UserID}
		if res.Width > 0 {
			w, h := int32(res.Width), int32(res.Height)
			p.Width, p.Height = &w, &h
		}
		a, err := s.Q.CreateAttachment(ctx, p)
		if err != nil {
			s.deleteObjects(ctx, []string{key})
			return nil, mapDBError(err, "attachment")
		}
		out = append(out, attachmentDTO(a))
	}
	return out, nil
}

// AttachmentURL returns a short-lived signed download URL.
func (s *Service) AttachmentURL(ctx context.Context, t Tenant, id uuid.UUID) (SignedURLDTO, error) {
	a, err := s.Q.GetAttachment(ctx, gen.GetAttachmentParams{WorkspaceID: t.WorkspaceID, ID: id})
	if err != nil {
		return SignedURLDTO{}, mapDBError(err, "attachment")
	}
	name := ""
	if a.OriginalFilename != nil {
		name = strings.TrimSuffix(*a.OriginalFilename, path.Ext(*a.OriginalFilename)) + path.Ext(a.ObjectKey)
	}
	u, err := s.Store.SignedURL(ctx, a.ObjectKey, s.Cfg.SignedURLTTL, name)
	if err != nil {
		return SignedURLDTO{}, httpx.Upstream("storage_unavailable", "could not sign the download URL", err)
	}
	return SignedURLDTO{URL: u, ExpiresAt: s.Now().Add(s.Cfg.SignedURLTTL).UTC()}, nil
}

// DeleteAttachment removes the row and the stored object.
func (s *Service) DeleteAttachment(ctx context.Context, t Tenant, id uuid.UUID) error {
	key, err := s.Q.DeleteAttachment(ctx, gen.DeleteAttachmentParams{WorkspaceID: t.WorkspaceID, ID: id})
	if err != nil {
		return mapDBError(err, "attachment")
	}
	s.deleteObjects(ctx, []string{key})
	return nil
}
