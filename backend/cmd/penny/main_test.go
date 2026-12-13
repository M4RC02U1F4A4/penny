package main

import (
	"bytes"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// env gives healthcheck a PENNY_LISTEN and nothing else.
func env(listen string) func(string) string {
	return func(name string) string {
		if name == "PENNY_LISTEN" {
			return listen
		}
		return ""
	}
}

func TestHealthcheck(t *testing.T) {
	status := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/healthz" {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{"status":"ok","version":"test"}`))
	}))
	defer srv.Close()
	listen := srv.Listener.Addr().String()

	var stderr bytes.Buffer
	if code := healthcheck(env(listen), &stderr, time.Second); code != 0 {
		t.Fatalf("healthy server: exit %d, want 0 (%s)", code, stderr.String())
	}

	status = http.StatusServiceUnavailable
	stderr.Reset()
	if code := healthcheck(env(listen), &stderr, time.Second); code != 1 {
		t.Fatalf("503: exit %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "503") {
		t.Errorf("503: stderr %q does not name the status", stderr.String())
	}
}

func TestHealthcheckNothingListening(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	listen := ln.Addr().String()
	ln.Close()

	var stderr bytes.Buffer
	if code := healthcheck(env(listen), &stderr, time.Second); code != 1 {
		t.Fatalf("nothing listening: exit %d, want 1", code)
	}
}

func TestHealthcheckTimeout(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-release
	}))
	defer srv.Close()
	defer close(release)

	start := time.Now()
	var stderr bytes.Buffer
	if code := healthcheck(env(srv.Listener.Addr().String()), &stderr, 100*time.Millisecond); code != 1 {
		t.Fatalf("server that never answers: exit %d, want 1", code)
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Errorf("gave up after %s, want about the 100ms timeout", elapsed)
	}
}

func TestHealthcheckBadConfiguration(t *testing.T) {
	var stderr bytes.Buffer
	// Exit 1, never 2: Docker reserves 2 for health checks.
	if code := healthcheck(env("8080"), &stderr, time.Second); code != 1 {
		t.Fatalf("bad PENNY_LISTEN: exit %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "PENNY_LISTEN") {
		t.Errorf("stderr %q does not name PENNY_LISTEN", stderr.String())
	}
}

func TestProbeAddress(t *testing.T) {
	for listen, want := range map[string]string{
		":8080":          "127.0.0.1:8080",
		"0.0.0.0:8080":   "127.0.0.1:8080",
		"[::]:8080":      "[::1]:8080",
		"127.0.0.1:9000": "127.0.0.1:9000",
		"[::1]:9000":     "[::1]:9000",
		"localhost:8080": "localhost:8080",
	} {
		if got := probeAddress(listen); got != want {
			t.Errorf("probeAddress(%q) = %q, want %q", listen, got, want)
		}
	}
}
