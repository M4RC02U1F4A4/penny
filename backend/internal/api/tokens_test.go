package api

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestTokenShownOnce(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	script := alice.tokenClient("read")
	if !strings.HasPrefix(script.token, "pny_") {
		t.Fatalf("token %q", script.token)
	}
	r := alice.must(http.MethodGet, "/tokens", nil, http.StatusOK, nil)
	if strings.Contains(string(r.body), script.token) || strings.Contains(string(r.body), `"token"`) {
		t.Fatalf("list shows the token: %s", r.body)
	}
	var stored int
	if err := ts.store.DB().QueryRow(`SELECT COUNT(*) FROM api_tokens WHERE token_hash = $1`, script.token).Scan(&stored); err != nil || stored != 0 {
		t.Fatalf("token stored in clear: %d %v", stored, err)
	}
	script.must(http.MethodGet, "/me", nil, http.StatusOK, nil)
}

func TestReadTokenRefusesWrites(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	script := alice.tokenClient("read")
	script.wantProblem(http.MethodPatch, "/me", map[string]any{"display_name": "x"}, http.StatusForbidden, codeSessionRequired)
	ts.api.handle(http.MethodPost, "/probe", Data, func(w http.ResponseWriter, r *http.Request, c *Caller) error {
		w.WriteHeader(http.StatusNoContent)
		return nil
	})
	script.wantProblem(http.MethodPost, "/probe", map[string]any{}, http.StatusForbidden, codeTokenReadOnly)
	alice.tokenClient("read-write").must(http.MethodPost, "/probe", map[string]any{}, http.StatusNoContent, nil)
}

func TestTokenCannotManageTokens(t *testing.T) {
	ts := newTestServer(t)
	script := ts.register("alice").tokenClient("read-write")
	script.wantProblem(http.MethodGet, "/tokens", nil, http.StatusForbidden, codeSessionRequired)
	script.wantProblem(http.MethodPost, "/tokens", map[string]any{"name": "x", "scope": "read"}, http.StatusForbidden, codeSessionRequired)
	script.wantProblem(http.MethodPost, "/me/password", map[string]any{}, http.StatusForbidden, codeSessionRequired)
}

func TestRevokedToken(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	script := alice.tokenClient("read")
	var list struct{ Items []struct{ ID string } }
	alice.must(http.MethodGet, "/tokens", nil, http.StatusOK, &list)
	alice.must(http.MethodDelete, "/tokens/"+list.Items[0].ID, nil, http.StatusNoContent, nil)
	script.wantProblem(http.MethodGet, "/me", nil, http.StatusUnauthorized, codeUnauthorized)
	bad := &client{ts: ts, http: &http.Client{}, token: "nope"}
	bad.wantProblem(http.MethodGet, "/me", nil, http.StatusUnauthorized, codeUnauthorized)
}

func TestLastUsedResolution(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	script := alice.tokenClient("read")
	lastUsed := func() string {
		var s string
		_ = ts.store.DB().QueryRow(`SELECT COALESCE(last_used_at, '') FROM api_tokens`).Scan(&s)
		return s
	}
	script.must(http.MethodGet, "/me", nil, http.StatusOK, nil)
	first := lastUsed()
	ts.clock.Advance(30 * time.Second)
	script.must(http.MethodGet, "/me", nil, http.StatusOK, nil)
	if lastUsed() != first {
		t.Fatal("written twice within a minute")
	}
	ts.clock.Advance(time.Minute)
	script.must(http.MethodGet, "/me", nil, http.StatusOK, nil)
	if lastUsed() == first {
		t.Fatal("not written after a minute")
	}
}
