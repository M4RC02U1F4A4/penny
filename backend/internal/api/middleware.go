package api

import (
	"context"
	"fmt"
	"math"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"runtime/debug"
	"strings"
	"time"
)

// contentSecurityPolicy keeps the app to its own origin: no inline or
// remote scripts, no framing. Inline style attributes are allowed (charts
// set sizes and colours with them).
const contentSecurityPolicy = "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; font-src 'self'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'"

// hsts keeps browsers on https for a year once they have seen it.
const hsts = "max-age=31536000"

// securityHeaders sets the headers of every response. With secure cookies
// Penny is served over https (a proxy terminates TLS), so it asks for HSTS
// too.
func (a *api) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy", contentSecurityPolicy)
		h.Set("X-Frame-Options", "DENY")
		if a.cfg.SecureCookies {
			h.Set("Strict-Transport-Security", hsts)
		}
		next.ServeHTTP(w, r)
	})
}

// noStore: no answer of the API is ever cached, errors included.
func noStore(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isAPI(r.URL.Path) {
			w.Header().Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}

// Body limits: the batch and the import carry many rows at once.
const (
	batchBodyLimit  = 8 << 20
	importBodyLimit = 64 << 20
)

func bodyLimit(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		limit := int64(defaultBodyLimit)
		switch r.URL.Path {
		case Prefix + "/transactions/batch":
			limit = batchBodyLimit
		case Prefix + "/import":
			limit = importBodyLimit
		}
		r.Body = http.MaxBytesReader(w, r.Body, limit)
		next.ServeHTTP(w, r)
	})
}

// csrf refuses a non-safe request carried by the browser's cookie unless it
// is JSON and, when the browser names its origin, from this host. Requests
// with an Authorization header carry no ambient credential and pass.
func (a *api) csrf(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isAPI(r.URL.Path) || safeMethod(r.Method) || r.Header.Get("Authorization") != "" {
			next.ServeHTTP(w, r)
			return
		}
		if o := r.Header.Get("Origin"); o != "" {
			u, err := url.Parse(o)
			if err != nil || u.Host != r.Host {
				writeProblem(w, problem(http.StatusForbidden, codeCSRFRejected, "cross-origin request refused"))
				return
			}
		}
		if r.ContentLength != 0 || r.Header.Get("Content-Type") != "" {
			if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
				writeProblem(w, problem(http.StatusForbidden, codeCSRFRejected, "the body must be application/json"))
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func safeMethod(m string) bool {
	return m == http.MethodGet || m == http.MethodHead || m == http.MethodOptions
}

// logInfo travels in the request's context so that the authentication can
// tell the log line who called.
type logInfo struct{ userID string }

type logKey struct{}

func setLogUser(r *http.Request, id string) {
	if li, ok := r.Context().Value(logKey{}).(*logInfo); ok {
		li.userID = id
	}
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	if s.status == 0 {
		s.status = code
	}
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusRecorder) Write(b []byte) (int, error) {
	if s.status == 0 {
		s.status = http.StatusOK
	}
	return s.ResponseWriter.Write(b)
}

func (s *statusRecorder) Unwrap() http.ResponseWriter { return s.ResponseWriter }

// logRequests writes one line per API request: method, route template,
// status, duration and user id. Never the path with its ids, the query
// string or the body.
func (a *api) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isAPI(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		start := a.now()
		li := &logInfo{}
		r = r.WithContext(context.WithValue(r.Context(), logKey{}, li))
		rec := &statusRecorder{ResponseWriter: w}
		next.ServeHTTP(rec, r)
		route := r.Pattern
		if route == "" {
			route = "unmatched"
		}
		a.log.Info("request",
			"method", r.Method,
			"route", route,
			"status", rec.status,
			"duration_ms", a.now().Sub(start).Milliseconds(),
			"user", li.userID,
		)
	})
}

// recovered turns a panic into a logged 500 that names only the route.
func (a *api) recovered(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			v := recover()
			if v == nil {
				return
			}
			if v == http.ErrAbortHandler {
				panic(v)
			}
			a.log.Error("panic serving a request", "method", r.Method, "route", r.Pattern,
				"panic", fmt.Sprint(v), "stack", string(debug.Stack()))
			writeProblem(w, problem(http.StatusInternalServerError, codeInternal, "internal error"))
		}()
		next.ServeHTTP(w, r)
	})
}

// rateLimited is a 429 that says when to come back.
func rateLimited(retryAfter time.Duration) *Problem {
	p := problem(http.StatusTooManyRequests, codeRateLimited, "too many attempts, try again later")
	p.retryAfter = max(1, int(math.Ceil(retryAfter.Seconds())))
	return p
}

// clientAddress is the key of the per-address limits: the connection's
// address or, behind a trusted proxy, the last element of the configured
// header when it is an IP address. IPv6 counts by /56.
func (a *api) clientAddress(r *http.Request) string {
	if a.cfg.ClientIPHeader != "" {
		if values := r.Header.Values(a.cfg.ClientIPHeader); len(values) > 0 {
			elements := strings.Split(values[len(values)-1], ",")
			if k, ok := addressKey(strings.TrimSpace(elements[len(elements)-1])); ok {
				return k
			}
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if a.cfg.ClientIPHeader == "" {
		a.warnSharedAddress(host)
	}
	if k, ok := addressKey(host); ok {
		return k
	}
	return host
}

// warnSharedAddress logs once that the limits may count every client as
// one when a request comes from a private or loopback address and no
// client address header is configured: that is what a reverse proxy in
// front of Penny looks like.
func (a *api) warnSharedAddress(host string) {
	addr, err := netip.ParseAddr(host)
	if err != nil {
		return
	}
	addr = addr.Unmap()
	if !addr.IsLoopback() && !addr.IsPrivate() {
		return
	}
	a.sharedAddressOnce.Do(func() {
		a.log.Warn("a request came from a private or loopback address and PENNY_CLIENT_IP_HEADER is not set: " +
			"behind a reverse proxy every client shares the proxy's address in the login limits")
	})
}

func addressKey(s string) (string, bool) {
	addr, err := netip.ParseAddr(s)
	if err != nil {
		return "", false
	}
	addr = addr.Unmap().WithZone("")
	if addr.Is4() {
		return addr.String(), true
	}
	network, err := addr.Prefix(56)
	if err != nil {
		return "", false
	}
	return network.String(), true
}
