package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"

	"github.com/M4RC02U1F4A4/penny/backend/internal/exportdoc"
	"github.com/M4RC02U1F4A4/penny/backend/internal/store"
)

func (a *api) export(w http.ResponseWriter, r *http.Request, c *Caller) error {
	doc, err := a.store.Export(r.Context(), c.UserID())
	if err != nil {
		return err
	}
	w.Header().Set("Content-Disposition", `attachment; filename="penny-export-`+a.today().String()+`.json"`)
	writeJSON(w, http.StatusOK, doc)
	return nil
}

// importDoc loads a document into the caller. The server runs one import
// at a time, whoever asks: an import reads a large body and holds the
// write lock of every user for its whole run.
func (a *api) importDoc(w http.ResponseWriter, r *http.Request, c *Caller) error {
	if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
		return problem(http.StatusBadRequest, codeInvalidRequest, "the body must be application/json")
	}
	select {
	case a.importing <- struct{}{}:
		defer func() { <-a.importing }()
	default:
		return problem(http.StatusConflict, codeImportInProgress, "another import is running, try again later")
	}
	body, err := io.ReadAll(r.Body)
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return problem(http.StatusRequestEntityTooLarge, codePayloadTooLarge, "the document is too large")
	}
	if err != nil {
		return err
	}
	var h exportdoc.Header
	if err := json.Unmarshal(body, &h); err != nil {
		return problem(http.StatusBadRequest, codeInvalidRequest, "the body is not a JSON object")
	}
	if h.Format != exportdoc.Format || h.Version != exportdoc.Version {
		return problem(http.StatusUnprocessableEntity, "export_version_unsupported", "this server reads penny documents of version 1")
	}
	var doc exportdoc.Document
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&doc); err != nil {
		return problem(http.StatusBadRequest, codeInvalidRequest, "the document is not the expected JSON: "+err.Error())
	}
	if ps := exportdoc.Validate(doc); len(ps) > 0 {
		fs := make([]FieldError, len(ps))
		for i, p := range ps {
			fs[i] = FieldError{Field: p.Path, Code: p.Code}
		}
		return invalid(fs...)
	}
	err = a.store.Import(r.Context(), c.UserID(), doc)
	var ie *store.ImportError
	if errors.As(err, &ie) {
		code := codeInvalid
		var conflict *store.Conflict
		var inv *store.Invalid
		switch {
		case errors.As(ie.Err, &conflict):
			code = conflict.Code
		case errors.As(ie.Err, &inv):
			code = inv.Code
		case errors.Is(ie.Err, store.ErrNotFound):
			code = codeNotFound
		default:
			return ie.Err
		}
		return invalid(FieldError{Field: ie.Path, Code: code})
	}
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"accounts": len(doc.Accounts), "categories": len(doc.Categories), "merchants": len(doc.Merchants),
		"valuations": len(doc.Valuations), "transactions": len(doc.Transactions), "transfers": len(doc.Transfers),
		"series": len(doc.Series), "occurrences": len(doc.Occurrences),
	})
	return nil
}
