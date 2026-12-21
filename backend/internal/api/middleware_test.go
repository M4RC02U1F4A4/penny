package api

import (
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"testing"
)

func TestNoStoreOnEveryAPIResponse(t *testing.T) {
	ts := newTestServer(t)
	anon := ts.browser()
	for _, path := range []string{"/auth/config", "/me", "/nothing-here", "/openapi.json"} {
		r := anon.do(http.MethodGet, path, nil)
		if r.header.Get("Cache-Control") != "no-store" {
			t.Errorf("%s (%d): Cache-Control %q", path, r.status, r.header.Get("Cache-Control"))
		}
	}
}

func TestSecurityHeaders(t *testing.T) {
	ts := newTestServer(t)
	r := ts.browser().do(http.MethodGet, "/auth/config", nil)
	csp := r.header.Get("Content-Security-Policy")
	if !strings.Contains(csp, "script-src 'self'") || strings.Contains(csp, "unsafe-eval") || strings.Contains(csp, "http") {
		t.Errorf("CSP %q", csp)
	}
	if r.header.Get("X-Content-Type-Options") != "nosniff" || r.header.Get("Referrer-Policy") != "no-referrer" {
		t.Errorf("headers %v", r.header)
	}
}

// Issue #83: HSTS with secure cookies, not without.
func TestHSTSWithSecureCookies(t *testing.T) {
	ts := newTestServer(t) // secure cookies off
	if h := ts.browser().do(http.MethodGet, "/auth/config", nil).header.Get("Strict-Transport-Security"); h != "" {
		t.Fatalf("HSTS without secure cookies: %q", h)
	}
	ts.api.cfg.SecureCookies = true
	for _, path := range []string{"/auth/config", "/healthz", "/nothing-here"} {
		if h := ts.browser().do(http.MethodGet, path, nil).header.Get("Strict-Transport-Security"); h != "max-age=31536000" {
			t.Fatalf("%s: HSTS %q", path, h)
		}
	}
}

func TestUnknownRouteIsProblemJSON(t *testing.T) {
	ts := newTestServer(t)
	ts.browser().wantProblem(http.MethodGet, "/nothing-here", nil, http.StatusNotFound, codeNotFound)
}

func TestLogsCarryNoQueryOrBody(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	alice.do(http.MethodGet, "/me?q=Supermercato", nil)
	alice.do(http.MethodPatch, "/me", map[string]any{"display_name": "Pizzeria Il Forno"})
	logs := ts.logs.String()
	if strings.Contains(logs, "Supermercato") || strings.Contains(logs, "Pizzeria") || strings.Contains(logs, testPassword) {
		t.Fatalf("logs leak data: %s", logs)
	}
	if !strings.Contains(logs, `"route":"PATCH /api/v1/me"`) || !strings.Contains(logs, `"user":"`+alice.user.ID+`"`) {
		t.Fatalf("logs miss route or user: %s", logs)
	}
}

// Issue #82: requests from a private or loopback address with no client
// address header log one warning.
func TestSharedAddressWarning(t *testing.T) {
	const warning = "PENNY_CLIENT_IP_HEADER"
	ts := newTestServer(t) // the test client comes from 127.0.0.1
	ts.register("alice")
	for range 3 {
		ts.browser().do(http.MethodPost, "/auth/login", map[string]any{"username": "alice", "password": testPassword})
	}
	if n := strings.Count(ts.logs.String(), warning); n != 1 {
		t.Fatalf("%d warnings: %s", n, ts.logs.String())
	}

	ts = newTestServer(t)
	ts.api.cfg.ClientIPHeader = "X-Forwarded-For"
	ts.register("alice")
	if strings.Contains(ts.logs.String(), warning) {
		t.Fatalf("warning with the header set: %s", ts.logs.String())
	}
}

func TestHealthz(t *testing.T) {
	ts := newTestServer(t)
	r := ts.browser().do(http.MethodGet, "/healthz", nil)
	if r.status != http.StatusOK || !strings.Contains(string(r.body), `"status":"ok"`) {
		t.Fatalf("%d %s", r.status, r.body)
	}
}

// Issue #84: readiness checks the database.
func TestReadyz(t *testing.T) {
	ts := newTestServer(t)
	r := ts.browser().do(http.MethodGet, "/readyz", nil)
	if r.status != http.StatusOK || !strings.Contains(string(r.body), `"status":"ok"`) || r.header.Get("Cache-Control") != "no-store" {
		t.Fatalf("%d %s %v", r.status, r.body, r.header)
	}
	_ = ts.store.Close()
	r = ts.browser().do(http.MethodGet, "/readyz", nil)
	if r.status != http.StatusServiceUnavailable || !strings.Contains(string(r.body), `"status":"unavailable"`) {
		t.Fatalf("closed database: %d %s", r.status, r.body)
	}
	if r := ts.browser().do(http.MethodGet, "/healthz", nil); r.status != http.StatusOK {
		t.Fatalf("liveness: %d", r.status)
	}
}

func TestStaticFallsBackToIndex(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(dir+"/index.html", []byte("<!doctype html><title>Penny</title>"), 0o600); err != nil {
		t.Fatal(err)
	}
	ts := newTestServer(t)
	ts.api.cfg.StaticDir = dir
	ts.api.mux.HandleFunc("/", ts.api.serveStatic)
	for _, path := range []string{"/", "/movimenti", "/conti/123"} {
		res, err := http.Get(ts.srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != http.StatusOK || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/html") {
			t.Errorf("%s: %d %s", path, res.StatusCode, res.Header.Get("Content-Type"))
		}
	}
	res, _ := http.Get(ts.srv.URL + "/assets/missing.js")
	res.Body.Close()
	if res.StatusCode != http.StatusNotFound {
		t.Errorf("missing asset: %d", res.StatusCode)
	}
}

func TestStaticCaching(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(dir+"/assets", 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"index.html", "sw.js", "manifest.webmanifest", "assets/index-abc123.js"} {
		if err := os.WriteFile(dir+"/"+name, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	ts := newTestServer(t)
	ts.api.cfg.StaticDir = dir
	ts.api.mux.HandleFunc("/", ts.api.serveStatic)
	for path, want := range map[string]string{
		"/":                       "no-cache",
		"/sw.js":                  "no-cache",
		"/manifest.webmanifest":   "no-cache",
		"/assets/index-abc123.js": "public, max-age=31536000, immutable",
	} {
		res, err := http.Get(ts.srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if got := res.Header.Get("Cache-Control"); res.StatusCode != http.StatusOK || got != want {
			t.Errorf("%s: %d, Cache-Control %q, want %q", path, res.StatusCode, got, want)
		}
		if path == "/manifest.webmanifest" && res.Header.Get("Content-Type") != "application/manifest+json" {
			t.Errorf("manifest type: %q", res.Header.Get("Content-Type"))
		}
	}
}

func TestCSRF(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	req, _ := http.NewRequest(http.MethodPatch, ts.srv.URL+Prefix+"/me", strings.NewReader(`{"display_name":"x"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "https://evil.example.org")
	res, err := alice.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("cross-origin PATCH: %d", res.StatusCode)
	}
	req, _ = http.NewRequest(http.MethodPatch, ts.srv.URL+Prefix+"/me", strings.NewReader(`display_name=x`))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, _ = alice.http.Do(req)
	res.Body.Close()
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("form PATCH: %d", res.StatusCode)
	}
}

// Issue #261: a panic is logged with its route, and the request still has
// its own line.
func TestPanicIsLoggedWithItsRoute(t *testing.T) {
	ts := newTestServer(t)
	ts.api.handle(http.MethodGet, "/boom/{id}", Public, func(http.ResponseWriter, *http.Request, *Caller) error { panic("broken") })
	if r := ts.browser().do(http.MethodGet, "/boom/1", nil); r.status != http.StatusInternalServerError {
		t.Fatalf("status %d", r.status)
	}
	var panics, requests int
	for _, line := range strings.Split(strings.TrimSpace(ts.logs.String()), "\n") {
		var l struct {
			Msg, Route string
			Status     int
		}
		if err := json.Unmarshal([]byte(line), &l); err != nil {
			t.Fatal(err)
		}
		if l.Route != "GET "+Prefix+"/boom/{id}" {
			continue
		}
		switch l.Msg {
		case "panic serving a request":
			panics++
		case "request":
			requests++
			if l.Status != http.StatusInternalServerError {
				t.Errorf("logged status %d", l.Status)
			}
		}
	}
	if panics != 1 || requests != 1 {
		t.Fatalf("%d panic lines and %d request lines: %s", panics, requests, ts.logs)
	}
}
