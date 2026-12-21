// Package api is the HTTP face of Penny: the JSON API under /api/v1, its
// OpenAPI document, the health check and, when a directory is configured,
// the built frontend. It holds no interface text and produces no HTML.
package api

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/M4RC02U1F4A4/penny/backend/internal/civil"
	"github.com/M4RC02U1F4A4/penny/backend/internal/config"
	"github.com/M4RC02U1F4A4/penny/backend/internal/ratelimit"
	"github.com/M4RC02U1F4A4/penny/backend/internal/store"
)

// Prefix is where the API lives.
const Prefix = "/api/v1"

// Options is what the API is built from.
type Options struct {
	Store   *store.Store
	Config  config.Config
	Logger  *slog.Logger // nil: nothing is logged
	Now     func() time.Time
	Version string
	// PushPublicKey is the VAPID key browsers subscribe with, and Notifier
	// checks a user's budgets after a write that may move them (issue
	// #156). Without them there are no notifications.
	PushPublicKey string
	Notifier      BudgetNotifier
}

// BudgetNotifier is told when a user's money moved (notify.Notifier).
type BudgetNotifier interface {
	Budgets(ctx context.Context, userID string)
}

// Access says who may call a route.
type Access int

const (
	// Public routes need no credentials.
	Public Access = iota
	// Session routes need a browser session: a token is refused.
	Session
	// Admin routes need a browser session of an administrator.
	Admin
	// Data routes take a session or a token; a read token only for safe
	// methods.
	Data
)

// Route is one registered operation.
type Route struct {
	Method  string
	Pattern string // relative to Prefix, e.g. /accounts/{id}
	Access  Access
}

type handlerFunc func(w http.ResponseWriter, r *http.Request, c *Caller) error

type api struct {
	store   *store.Store
	cfg     config.Config
	log     *slog.Logger
	now     func() time.Time
	version string

	pushPublicKey string
	notifier      BudgetNotifier

	loginIP *ratelimit.Limiter
	// loginUser counts failures per user and client address, so a stranger
	// cannot lock a user out; loginUserAny is a looser cap per user against
	// guessing from many addresses.
	loginUser    *ratelimit.Limiter
	loginUserAny *ratelimit.Limiter
	// loginUnknown and loginUnknownAny do the same for usernames that do
	// not exist, so both cases answer 429 at the same counts.
	loginUnknown    *ratelimit.Limiter
	loginUnknownAny *ratelimit.Limiter
	// sharedAddressOnce logs that clients may share one address.
	sharedAddressOnce sync.Once

	// importing holds the one import the server runs at a time.
	importing chan struct{}

	mux    *http.ServeMux
	routes []Route
}

// Login limits: attempts per client address, failures per username.
const (
	loginPerIP       = 10
	loginIPWindow    = time.Minute
	loginFailures    = 5
	loginFailuresAny = 50
	loginUserWindow  = 15 * time.Minute
	defaultBodyLimit = 1 << 20
)

// New returns the whole handler.
func New(o Options) http.Handler { return build(o).handler() }

func build(o Options) *api {
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Logger == nil {
		o.Logger = slog.New(slog.DiscardHandler)
	}
	if o.Version == "" {
		o.Version = "dev"
	}
	a := &api{
		store:           o.Store,
		cfg:             o.Config,
		log:             o.Logger,
		now:             o.Now,
		version:         o.Version,
		pushPublicKey:   o.PushPublicKey,
		notifier:        o.Notifier,
		loginIP:         ratelimit.New(loginPerIP, loginIPWindow, o.Now),
		loginUser:       ratelimit.New(loginFailures, loginUserWindow, o.Now),
		loginUserAny:    ratelimit.New(loginFailuresAny, loginUserWindow, o.Now),
		loginUnknown:    ratelimit.New(loginFailures, loginUserWindow, o.Now),
		loginUnknownAny: ratelimit.New(loginFailuresAny, loginUserWindow, o.Now),
		importing:       make(chan struct{}, 1),
		mux:             http.NewServeMux(),
	}
	a.registerRoutes()
	a.mux.HandleFunc("GET /healthz", a.health)
	a.mux.HandleFunc("GET /readyz", a.ready)
	a.mux.HandleFunc("GET "+Prefix+"/openapi.json", a.openAPI)
	a.mux.HandleFunc(Prefix+"/", func(w http.ResponseWriter, r *http.Request) {
		writeProblem(w, problem(http.StatusNotFound, codeNotFound, "no such route"))
	})
	if a.cfg.StaticDir != "" {
		a.mux.HandleFunc("/", a.serveStatic)
	}
	return a
}

// handle registers an operation of the API.
func (a *api) handle(method, pattern string, access Access, h handlerFunc) {
	a.routes = append(a.routes, Route{Method: method, Pattern: pattern, Access: access})
	a.mux.HandleFunc(method+" "+Prefix+pattern, func(w http.ResponseWriter, r *http.Request) {
		c, err := a.authenticate(w, r, access)
		if err == nil {
			err = h(w, r, c)
		}
		if err != nil {
			a.fail(w, r, err)
			return
		}
		if method != http.MethodGet && c != nil && c.User.ID != "" && a.notifier != nil && movesBudgets(pattern) {
			// After the answer, on its own: a budget that went over is told.
			go a.notifier.Budgets(context.WithoutCancel(r.Context()), c.UserID())
		}
	})
}

func (a *api) handler() http.Handler {
	var h http.Handler = a.mux
	h = a.csrf(h)
	h = bodyLimit(h)
	h = noStore(h)
	h = a.securityHeaders(h)
	// Inside the log: it sees the request the routes fill the pattern of,
	// and a panic still has its line (issue #261).
	h = a.recovered(h)
	return a.logRequests(h)
}

func (a *api) today() civil.Date { return civil.Today(a.cfg.Location, a.now()) }

// health is the liveness probe: the process answers. It touches nothing.
func (a *api) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "version": a.version})
}

// ready is the readiness probe: the database answers a query. It reads no
// user's data.
func (a *api) ready(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if err := a.store.Ping(r.Context()); err != nil {
		a.log.Warn("readiness check failed", "error", err.Error())
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unavailable"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func isAPI(path string) bool { return path == Prefix || strings.HasPrefix(path, Prefix+"/") }
