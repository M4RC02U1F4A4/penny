package api

import (
	"errors"
	"mime"
	"net/http"

	"github.com/M4RC02U1F4A4/penny/backend/internal/exportdoc"
	"github.com/M4RC02U1F4A4/penny/backend/internal/store"
)

func (a *api) export(w http.ResponseWriter, r *http.Request, c *Caller) error {
	doc, err := a.store.Export(r.Context(), c.UserID(), a.today())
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
	// One pass over the body, which stops at the first list past its
	// limit (issue #209); the answers are the ones of a whole decoding.
	doc, err := exportdoc.Decode(r.Body)
	var tooLarge *http.MaxBytesError
	var tooLong *exportdoc.LimitError
	switch {
	case errors.As(err, &tooLarge):
		return problem(http.StatusRequestEntityTooLarge, codePayloadTooLarge, "the document is too large")
	case errors.Is(err, exportdoc.ErrNotObject):
		return problem(http.StatusBadRequest, codeInvalidRequest, "the body is not a JSON object")
	case errors.Is(err, exportdoc.ErrVersion):
		return problem(http.StatusUnprocessableEntity, "export_version_unsupported", "this server reads penny documents of version 1")
	case errors.As(err, &tooLong):
		return invalid(FieldError{Field: tooLong.Path, Code: tooLong.Code})
	case err != nil:
		return problem(http.StatusBadRequest, codeInvalidRequest, "the document is not the expected JSON: "+err.Error())
	}
	if ps := exportdoc.Validate(doc); len(ps) > 0 {
		fs := make([]FieldError, len(ps))
		for i, p := range ps {
			fs[i] = FieldError{Field: p.Path, Code: p.Code}
		}
		return invalid(fs...)
	}
	err = a.store.Import(r.Context(), c.UserID(), doc, a.today())
	var ie *store.ImportError
	if errors.As(err, &ie) {
		f, ok := storeFieldError(ie.Err)
		if !ok {
			return ie.Err
		}
		// The row's path in the document; the store's field name, when it
		// has one, is in the detail.
		if f.Field != "" {
			f.Detail = f.Field + ": " + f.Detail
		}
		f.Field = ie.Path
		return invalid(f)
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
