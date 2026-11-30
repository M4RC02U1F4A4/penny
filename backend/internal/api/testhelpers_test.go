package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/M4RC02U1F4A4/penny/backend/internal/config"
	"github.com/M4RC02U1F4A4/penny/backend/internal/store"
)

const testPassword = "una password lunga"

// testClock is a settable clock shared by the API and the store.
type testClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *testClock) Now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.now }

func (c *testClock) Advance(d time.Duration) { c.mu.Lock(); c.now = c.now.Add(d); c.mu.Unlock() }

type testServer struct {
	t     *testing.T
	srv   *httptest.Server
	api   *api
	store *store.Store
	clock *testClock
	logs  *bytes.Buffer
}

func newTestServer(t *testing.T) *testServer {
	t.Helper()
	st, err := store.Open(context.Background(), t.TempDir()+"/penny.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	clock := &testClock{now: time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC)}
	st.SetClock(clock.Now)
	cfg := config.Defaults()
	cfg.SecureCookies = false
	logs := &bytes.Buffer{}
	a := build(Options{Store: st, Config: cfg, Now: clock.Now, Logger: slog.New(slog.NewJSONHandler(logs, nil))})
	srv := httptest.NewServer(a.handler())
	t.Cleanup(srv.Close)
	return &testServer{t: t, srv: srv, api: a, store: st, clock: clock, logs: logs}
}

// client is one caller: a browser with its cookie jar, or a script with a
// token.
type client struct {
	ts    *testServer
	http  *http.Client
	token string
	user  store.User
}

func (ts *testServer) browser() *client {
	jar, _ := cookiejar.New(nil)
	return &client{ts: ts, http: &http.Client{Jar: jar}}
}

// register creates a user through the API (the first is the administrator;
// later ones are created by admin when given) and returns its browser.
func (ts *testServer) register(username string) *client {
	ts.t.Helper()
	c := ts.browser()
	reg, err := ts.store.Registration(context.Background())
	if err != nil {
		ts.t.Fatal(err)
	}
	if reg != store.RegistrationFirstUser {
		if err := ts.store.SetRegistrationOpen(context.Background(), true); err != nil {
			ts.t.Fatal(err)
		}
		defer func() { _ = ts.store.SetRegistrationOpen(context.Background(), false) }()
	}
	var u store.User
	c.must(http.MethodPost, "/auth/register", map[string]any{"username": username, "password": testPassword}, http.StatusCreated, &u)
	c.user = u
	return c
}

// tokenClient returns a script client of the same user with a new token.
func (c *client) tokenClient(scope string) *client {
	c.ts.t.Helper()
	var out struct {
		Token string `json:"token"`
	}
	c.must(http.MethodPost, "/tokens", map[string]any{"name": "test-" + scope, "scope": scope}, http.StatusCreated, &out)
	return &client{ts: c.ts, http: &http.Client{}, token: out.Token, user: c.user}
}

type response struct {
	status int
	header http.Header
	body   []byte
}

func (r response) problem() Problem {
	var p Problem
	_ = json.Unmarshal(r.body, &p)
	return p
}

func (c *client) do(method, path string, body any) response {
	c.ts.t.Helper()
	var rd io.Reader
	if body != nil {
		if s, ok := body.(string); ok {
			rd = strings.NewReader(s)
		} else {
			b, err := json.Marshal(body)
			if err != nil {
				c.ts.t.Fatal(err)
			}
			rd = bytes.NewReader(b)
		}
	}
	url := path
	if !strings.HasPrefix(path, "/healthz") && !strings.HasPrefix(path, "/readyz") && !strings.HasPrefix(path, Prefix) {
		url = Prefix + path
	}
	req, err := http.NewRequest(method, c.ts.srv.URL+url, rd)
	if err != nil {
		c.ts.t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	res, err := c.http.Do(req)
	if err != nil {
		c.ts.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return response{status: res.StatusCode, header: res.Header, body: b}
}

// must does a request, checks the status and decodes the body into out
// (when not nil).
func (c *client) must(method, path string, body any, status int, out any) response {
	c.ts.t.Helper()
	r := c.do(method, path, body)
	if r.status != status {
		c.ts.t.Fatalf("%s %s: status %d, want %d: %s", method, path, r.status, status, r.body)
	}
	if out != nil {
		if err := json.Unmarshal(r.body, out); err != nil {
			c.ts.t.Fatalf("%s %s: decode: %v: %s", method, path, err, r.body)
		}
	}
	return r
}

// wantProblem checks a problem response's status and code.
func (c *client) wantProblem(method, path string, body any, status int, code string) Problem {
	c.ts.t.Helper()
	r := c.do(method, path, body)
	p := r.problem()
	if r.status != status || p.Code != code {
		c.ts.t.Fatalf("%s %s: %d %q, want %d %q: %s", method, path, r.status, p.Code, status, code, r.body)
	}
	if ct := r.header.Get("Content-Type"); ct != "application/problem+json" {
		c.ts.t.Fatalf("%s %s: content type %q", method, path, ct)
	}
	return p
}
