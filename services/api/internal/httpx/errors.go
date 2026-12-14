// Package httpx holds Folio's HTTP plumbing: problem+json errors, strict JSON
// decoding, a calendar Date type and small request helpers.
package httpx

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
)

// Error is an API error rendered as application/problem+json.
type Error struct {
	Status  int            `json:"-"`
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Details map[string]any `json:"details,omitempty"`
	cause   error
}

func (e *Error) Error() string {
	if e.cause != nil {
		return fmt.Sprintf("%s: %s: %v", e.Code, e.Message, e.cause)
	}
	return e.Code + ": " + e.Message
}

func (e *Error) Unwrap() error { return e.cause }

// WithDetail attaches a detail field (e.g. the offending item index).
func (e *Error) WithDetail(k string, v any) *Error {
	if e.Details == nil {
		e.Details = map[string]any{}
	}
	e.Details[k] = v
	return e
}

func newErr(status int, code, msg string, cause error) *Error {
	return &Error{Status: status, Code: code, Message: msg, cause: cause}
}

// Constructors for the error classes the API uses.
func BadRequest(msg string) *Error { return newErr(http.StatusBadRequest, "bad_request", msg, nil) }
func Validation(msg string) *Error {
	return newErr(http.StatusUnprocessableEntity, "validation_failed", msg, nil)
}
func ValidationErr(msg string, cause error) *Error {
	return newErr(http.StatusUnprocessableEntity, "validation_failed", msg, cause)
}
func NotFound(what string) *Error {
	return newErr(http.StatusNotFound, "not_found", what+" not found", nil)
}
func Conflict(code, msg string) *Error { return newErr(http.StatusConflict, code, msg, nil) }
func Unauthorized(msg string) *Error {
	return newErr(http.StatusUnauthorized, "unauthorized", msg, nil)
}
func Forbidden(msg string) *Error  { return newErr(http.StatusForbidden, "forbidden", msg, nil) }
func Gone(code, msg string) *Error { return newErr(http.StatusGone, code, msg, nil) }
func TooLarge(msg string) *Error {
	return newErr(http.StatusRequestEntityTooLarge, "payload_too_large", msg, nil)
}
func Unsupported(msg string) *Error {
	return newErr(http.StatusUnsupportedMediaType, "unsupported_media_type", msg, nil)
}
func Upstream(code, msg string, cause error) *Error {
	return newErr(http.StatusBadGateway, code, msg, cause)
}

// Internal wraps an unexpected error. The cause is logged, never rendered.
func Internal(cause error) *Error {
	return newErr(http.StatusInternalServerError, "internal_error", "an unexpected error occurred", cause)
}

// WriteError renders err as problem+json. Non-*Error values become 500s whose
// cause (possibly SQL text) is logged with the request id but not returned.
func WriteError(w http.ResponseWriter, r *http.Request, err error) {
	var apiErr *Error
	if !errors.As(err, &apiErr) {
		apiErr = Internal(err)
	}
	if apiErr.Status >= 500 {
		slog.ErrorContext(r.Context(), "request failed", "code", apiErr.Code, "err", err,
			"method", r.Method, "path", r.URL.Path, "request_id", RequestID(r.Context()))
	}
	body := struct {
		Error *Error `json:"error"`
	}{apiErr}
	writeJSON(w, apiErr.Status, "application/problem+json", body)
}
