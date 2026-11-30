package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/M4RC02U1F4A4/penny/backend/internal/store"
)

// The error codes of the API that are not owned by the store. The frontend
// maps every code to its own text; detail is for logs and curl.
const (
	codeInvalidRequest   = "invalid_request"
	codeValidationFailed = "validation_failed"
	codeInvalid          = "invalid"
	codeUnauthorized     = "unauthorized"
	codeForbidden        = "forbidden"
	codeSessionRequired  = "session_required"
	codeTokenReadOnly    = "token_read_only"
	codeCSRFRejected     = "csrf_rejected"
	codeNotFound         = "not_found"
	codeRateLimited      = "rate_limited"
	codePayloadTooLarge  = "payload_too_large"
	codeWrongPassword    = "wrong_password"
	codeImportInProgress = "import_in_progress"
	codeInternal         = "internal"
)

// FieldError is one field (or one line of a batch) that was refused.
type FieldError struct {
	Field  string `json:"field"`
	Code   string `json:"code"`
	Line   *int   `json:"line,omitempty"`
	Detail string `json:"detail,omitempty"`
}

// Problem is an RFC 9457 problem with the stable code of the API.
type Problem struct {
	Type       string       `json:"type"`
	Title      string       `json:"title"`
	Status     int          `json:"status"`
	Code       string       `json:"code"`
	Detail     string       `json:"detail,omitempty"`
	Errors     []FieldError `json:"errors,omitempty"`
	retryAfter int
}

func (p *Problem) Error() string { return p.Code + ": " + p.Detail }

func problem(status int, code, detail string, fields ...FieldError) *Problem {
	return &Problem{Type: "about:blank", Title: http.StatusText(status), Status: status, Code: code, Detail: detail, Errors: fields}
}

// invalid is a 422 validation_failed listing the refused fields.
func invalid(fields ...FieldError) *Problem {
	return problem(http.StatusUnprocessableEntity, codeValidationFailed, "some fields are not valid", fields...)
}

func field(name, code string) FieldError { return FieldError{Field: name, Code: code} }

// storeFieldError is the field error of a store error refusing one line of
// a batch or one row of an import; ok is false for an error that is not
// the data's fault.
func storeFieldError(err error) (f FieldError, ok bool) {
	var inv *store.Invalid
	var c *store.Conflict
	switch {
	case errors.As(err, &inv):
		return FieldError{Field: inv.Field, Code: inv.Code, Detail: inv.Detail}, true
	case errors.As(err, &c):
		return FieldError{Code: c.Code, Detail: c.Detail}, true
	case errors.Is(err, store.ErrNotFound):
		return FieldError{Code: codeNotFound, Detail: "a referenced row does not exist"}, true
	}
	return FieldError{}, false
}

func writeProblem(w http.ResponseWriter, p *Problem) {
	h := w.Header()
	h.Set("Content-Type", "application/problem+json")
	h.Set("Cache-Control", "no-store")
	if p.retryAfter > 0 {
		h.Set("Retry-After", strconv.Itoa(p.retryAfter))
	}
	w.WriteHeader(p.Status)
	_ = json.NewEncoder(w).Encode(p)
}

// fail answers a request that could not be served. Problems and the
// store's typed errors become their response; anything else is a 500 that
// says nothing to the client and logs only the route.
func (a *api) fail(w http.ResponseWriter, r *http.Request, err error) {
	var p *Problem
	var c *store.Conflict
	var inv *store.Invalid
	switch {
	case errors.As(err, &p):
	case errors.Is(err, store.ErrNotFound):
		p = problem(http.StatusNotFound, codeNotFound, "not found")
	case errors.As(err, &c):
		p = problem(http.StatusConflict, c.Code, c.Detail)
	case errors.As(err, &inv):
		p = problem(http.StatusUnprocessableEntity, inv.Code, inv.Detail, FieldError{Field: inv.Field, Code: inv.Code, Detail: inv.Detail})
	default:
		a.log.Error("request failed", "method", r.Method, "route", r.Pattern, "error", err.Error())
		p = problem(http.StatusInternalServerError, codeInternal, "internal error")
	}
	writeProblem(w, p)
}
