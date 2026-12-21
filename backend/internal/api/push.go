package api

import (
	"encoding/base64"
	"net/http"
	"strings"

	"github.com/M4RC02U1F4A4/penny/backend/internal/push"
	"github.com/M4RC02U1F4A4/penny/backend/internal/store"
)

// movesBudgets says whether a write to a route can move a budget: the
// notifier checks the user's budgets after it (issue #156).
func movesBudgets(pattern string) bool {
	for _, p := range []string{"/transactions", "/transfers", "/splits", "/budgets", "/events", "/recurring", "/occurrences", "/owed", "/categories", "/import"} {
		if pattern == p || strings.HasPrefix(pattern, p+"/") {
			return true
		}
	}
	return false
}

func (a *api) pushKey(w http.ResponseWriter, r *http.Request, c *Caller) error {
	if a.pushPublicKey == "" {
		return store.ErrNotFound
	}
	writeJSON(w, http.StatusOK, map[string]string{"public_key": a.pushPublicKey})
	return nil
}

func (a *api) listPushSubscriptions(w http.ResponseWriter, r *http.Request, c *Caller) error {
	items, err := a.store.ListPushSubscriptions(r.Context(), c.UserID())
	if err != nil {
		return err
	}
	if items == nil {
		items = []store.PushSubscription{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
	return nil
}

// pushBody is a browser's PushSubscription (its toJSON), with a label for
// the settings and the interface language it was made in.
type pushBody struct {
	Endpoint string `json:"endpoint"`
	Keys     struct {
		P256dh string `json:"p256dh"`
		Auth   string `json:"auth"`
	} `json:"keys"`
	Label    string  `json:"label"`
	Language *string `json:"language"`
}

func decodedLen(s string) int {
	b, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(s, "="))
	if err != nil {
		return -1
	}
	return len(b)
}

func (a *api) createPushSubscription(w http.ResponseWriter, r *http.Request, c *Caller) error {
	if a.pushPublicKey == "" {
		return store.ErrNotFound
	}
	var b pushBody
	if err := decode(r, &b); err != nil {
		return err
	}
	var fs []FieldError
	if len(b.Endpoint) > 2000 || !push.EndpointAllowed(b.Endpoint) {
		fs = append(fs, field("endpoint", "invalid"))
	}
	if decodedLen(b.Keys.P256dh) != 65 {
		fs = append(fs, field("keys.p256dh", "invalid"))
	}
	if decodedLen(b.Keys.Auth) != 16 {
		fs = append(fs, field("keys.auth", "invalid"))
	}
	b.Label = strings.TrimSpace(b.Label)
	fs = append(fs, checkText("label", b.Label, 100)...)
	if b.Language != nil && !languages[*b.Language] {
		fs = append(fs, field("language", "invalid"))
	}
	if len(fs) > 0 {
		return invalid(fs...)
	}
	// The installation's own URL is the contact the push service sees.
	origin := r.Header.Get("Origin")
	if origin == "" {
		origin = "https://" + r.Host
	}
	sub, err := a.store.AddPushSubscription(r.Context(), c.UserID(), store.NewPushSubscription{
		Endpoint: b.Endpoint, P256dh: strings.TrimRight(b.Keys.P256dh, "="), Auth: strings.TrimRight(b.Keys.Auth, "="),
		Label: b.Label, Language: b.Language, Origin: origin,
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, sub)
	return nil
}

func (a *api) deletePushSubscription(w http.ResponseWriter, r *http.Request, c *Caller) error {
	if err := a.store.DeletePushSubscription(r.Context(), c.UserID(), r.PathValue("id")); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
