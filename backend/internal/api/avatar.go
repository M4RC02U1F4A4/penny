package api

import (
	"encoding/base64"
	"net/http"
	"strings"
)

// avatarLimit bounds a profile picture: the web app sends a 256 px square
// of a few tens of kilobytes (issue #183).
const avatarLimit = 256 << 10

// avatarTypes are the pictures accepted, by content.
var avatarTypes = map[string]bool{"image/jpeg": true, "image/png": true, "image/webp": true}

type avatarBody struct {
	Image string `json:"image"`
}

// putAvatar stores the caller's picture, sent as base64 in JSON (browser
// writes must be JSON, see csrf).
func (a *api) putAvatar(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var b avatarBody
	if err := decode(r, &b); err != nil {
		return err
	}
	data, err := base64.StdEncoding.DecodeString(strings.TrimSpace(b.Image))
	switch {
	case err != nil || len(data) == 0:
		return invalid(field("image", codeInvalid))
	case len(data) > avatarLimit:
		return invalid(field("image", "too_long"))
	}
	kind := http.DetectContentType(data)
	if !avatarTypes[kind] {
		return invalid(field("image", codeInvalid))
	}
	if err := a.store.SetAvatar(r.Context(), c.UserID(), kind, data); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// getAvatar serves the caller's own picture. The web app asks for it with
// ?v=<avatar_at>, so a private cache is safe; it lasts a day, not longer,
// for a browser someone else may use after a logout (issue #210).
func (a *api) getAvatar(w http.ResponseWriter, r *http.Request, c *Caller) error {
	av, err := a.store.UserAvatar(r.Context(), c.UserID())
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", av.ContentType)
	w.Header().Set("Cache-Control", "private, max-age=86400")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, err = w.Write(av.Data)
	return err
}

func (a *api) deleteAvatar(w http.ResponseWriter, r *http.Request, c *Caller) error {
	if err := a.store.DeleteAvatar(r.Context(), c.UserID()); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
