// Package notify decides which push notifications go out (issue #156): one
// per payment of a series waiting to be confirmed, and one when a budget
// goes over its amount or above its pace in a period. Each goes out once,
// to every device of the user, with no amount in it: it shows on a locked
// screen.
package notify

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/url"
	"sync"
	"time"

	"github.com/M4RC02U1F4A4/penny/backend/internal/civil"
	"github.com/M4RC02U1F4A4/penny/backend/internal/push"
	"github.com/M4RC02U1F4A4/penny/backend/internal/report"
	"github.com/M4RC02U1F4A4/penny/backend/internal/store"
)

// Kinds of notification, as push_sent records them.
const (
	KindDue  = "due"
	KindOver = "over"
	KindPace = "pace"
)

// Sender delivers one message to one device (push.Sender).
type Sender interface {
	Send(ctx context.Context, sub push.Subscription, payload []byte) (gone bool, err error)
}

// Notifier sends what is new. Its passes run one at a time, so a message
// is never sent twice.
type Notifier struct {
	Store  *store.Store
	Sender Sender
	Loc    *time.Location
	Now    func() time.Time
	Log    *slog.Logger
	mu     sync.Mutex
	// retryAt holds, under mu, when a message no device took may be tried
	// again, by user, kind and ref (issue #211).
	retryAt map[string]time.Time

	// waiting are the users with a pass of Budgets waiting for mu: one is
	// enough, as it reads the data when it starts (issue #211).
	waitingMu sync.Mutex
	waiting   map[string]bool
}

// retryAfter is how long a message no device took waits before it is tried
// again: a device unreachable for a moment still gets it, and one that
// refuses it is not asked again on every write (issue #211).
const retryAfter = 15 * time.Minute

// Message is what the service worker shows: a title, a line under it, the
// page a tap opens, and a tag that replaces an older one of the same.
type Message struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	URL   string `json:"url"`
	Tag   string `json:"tag"`
}

// Run checks every user with a device: payments to confirm and budgets.
// The recurring runner calls it after its daily pass.
func (n *Notifier) Run(ctx context.Context) {
	n.mu.Lock()
	defer n.mu.Unlock()
	users, err := n.Store.PushUsers(ctx)
	if err != nil {
		n.Log.Error("push: users", "error", err.Error())
		return
	}
	today := civil.Today(n.Loc, n.Now())
	for _, u := range users {
		if u.Notifications.Due {
			n.due(ctx, u, today)
		}
		if u.Notifications.Over || u.Notifications.Pace {
			n.budgets(ctx, u, today)
		}
	}
	// A due date or a budget period this old does not come back.
	if err := n.Store.ForgetPushSentBefore(ctx, today.AddDays(-400)); err != nil {
		n.Log.Error("push: prune", "error", err.Error())
	}
	now := n.Now()
	for key, at := range n.retryAt {
		if !now.Before(at) {
			delete(n.retryAt, key)
		}
	}
}

// Budgets checks one user's budgets, after a write that may move them.
// When a pass for the user is already waiting, it returns at once: that
// pass will see this write too.
func (n *Notifier) Budgets(ctx context.Context, userID string) {
	n.waitingMu.Lock()
	if n.waiting[userID] {
		n.waitingMu.Unlock()
		return
	}
	if n.waiting == nil {
		n.waiting = map[string]bool{}
	}
	n.waiting[userID] = true
	n.waitingMu.Unlock()

	n.mu.Lock()
	defer n.mu.Unlock()
	// From here on a write may come after this pass has read: it waits.
	n.waitingMu.Lock()
	delete(n.waiting, userID)
	n.waitingMu.Unlock()
	users, err := n.Store.PushUsers(ctx)
	if err != nil {
		n.Log.Error("push: users", "error", err.Error())
		return
	}
	for _, u := range users {
		if u.UserID == userID && (u.Notifications.Over || u.Notifications.Pace) {
			n.budgets(ctx, u, civil.Today(n.Loc, n.Now()))
		}
	}
}

// due sends one message per payment waiting to be confirmed.
func (n *Notifier) due(ctx context.Context, u store.PushUser, today civil.Date) {
	series, err := n.Store.ListSeries(ctx, u.UserID, today)
	if err != nil {
		n.Log.Error("push: series", "error", err.Error())
		return
	}
	accounts, err := n.Store.ListAccounts(ctx, u.UserID, true, today)
	if err != nil {
		n.Log.Error("push: accounts", "error", err.Error())
		return
	}
	name := map[string]string{}
	for _, a := range accounts {
		name[a.ID] = a.Name
	}
	for _, s := range series {
		for _, o := range s.Pending {
			// Date is the day it posts, after a weekend shift (issue #231).
			if o.Date > today {
				continue
			}
			ref := s.ID + "|" + o.DueDate.String()
			n.send(ctx, u, KindDue, ref, today, func(t texts) Message {
				what := s.Description
				if s.Kind == store.SeriesTransfer && s.ToAccountID != nil {
					what = name[s.AccountID] + " → " + name[*s.ToAccountID]
				}
				body := name[s.AccountID]
				if o.Date < today {
					body = t.overdue + " · " + body
				}
				return Message{Title: t.due(what), Body: body, URL: "/ricorrenze", Tag: KindDue + ":" + ref}
			})
		}
	}
}

// budgets sends a message for each budget over its amount (or above its
// pace) in the period that contains today, once per period.
func (n *Notifier) budgets(ctx context.Context, u store.PushUser, today civil.Date) {
	defs, due, err := n.Store.LoadBudgets(ctx, u.UserID, today)
	if err != nil || len(defs) == 0 {
		if err != nil {
			n.Log.Error("push: budgets", "error", err.Error())
		}
		return
	}
	month := civil.StartOfMonth(today)
	to := civil.EndOfMonth(month)
	for _, d := range defs {
		if p, ok := report.BudgetPeriod(d, month); ok {
			to = max(to, p.To)
		}
	}
	data, err := n.Store.LoadReportData(ctx, u.UserID, to)
	if err != nil {
		n.Log.Error("push: report data", "error", err.Error())
		return
	}
	cats, err := n.Store.ListCategories(ctx, u.UserID)
	if err != nil {
		n.Log.Error("push: categories", "error", err.Error())
		return
	}
	catName, budgetCat := map[string]string{}, map[string]string{}
	for _, c := range cats {
		catName[c.ID] = c.Name
	}
	for _, d := range defs {
		budgetCat[d.ID] = catName[d.CategoryID]
	}
	for _, s := range report.Budgets(data, defs, due, month, today) {
		if s.To < today || s.From > today {
			continue
		}
		kind := ""
		switch {
		case s.Status == report.BudgetOver && u.Notifications.Over:
			kind = KindOver
		case s.Status == report.BudgetAbovePace && u.Notifications.Pace:
			kind = KindPace
		}
		if kind == "" {
			continue
		}
		ref := s.BudgetID + "|" + s.From.String()
		n.send(ctx, u, kind, ref, today, func(t texts) Message {
			title := t.over
			if kind == KindPace {
				title = t.pace
			}
			return Message{Title: title, Body: budgetCat[s.BudgetID], URL: "/budget", Tag: kind + ":" + ref}
		})
	}
}

// send delivers a message to every device of the user, in each device's
// language, and records it once at least one device took it: a message
// no device took is tried again on a pass retryAfter later.
func (n *Notifier) send(ctx context.Context, u store.PushUser, kind, ref string, today civil.Date, msg func(texts) Message) {
	key := u.UserID + "|" + kind + "|" + ref
	now := n.Now()
	if at, ok := n.retryAt[key]; ok && now.Before(at) {
		return
	}
	already, err := n.Store.PushSent(ctx, u.UserID, kind, ref)
	if err != nil {
		n.Log.Error("push: record", "error", err.Error())
		return
	}
	if already {
		return
	}
	sent := false
	for _, d := range u.Devices {
		lang := "it"
		switch {
		case u.Language != nil:
			lang = *u.Language
		case d.Language != nil:
			lang = *d.Language
		}
		payload, err := json.Marshal(msg(textsFor(lang)))
		if err != nil {
			continue
		}
		gone, err := n.Sender.Send(ctx, push.Subscription{Endpoint: d.Endpoint, P256dh: d.P256dh, Auth: d.Auth, Origin: d.Origin}, payload)
		switch {
		case gone:
			if err := n.Store.ForgetPushEndpoint(ctx, d.Endpoint); err != nil {
				n.Log.Error("push: forget device", "error", err.Error())
			}
		case err != nil:
			// The host only: the endpoint's path is a capability (issue #210).
			n.Log.Warn("push: not delivered", "host", endpointHost(d.Endpoint), "error", err.Error())
		default:
			sent = true
		}
	}
	if !sent {
		if n.retryAt == nil {
			n.retryAt = map[string]time.Time{}
		}
		n.retryAt[key] = now.Add(retryAfter)
		return
	}
	delete(n.retryAt, key)
	if _, err := n.Store.MarkPushSent(ctx, u.UserID, kind, ref, today); err != nil {
		n.Log.Error("push: record", "error", err.Error())
	}
}

// endpointHost is the push service's host of an endpoint.
func endpointHost(endpoint string) string {
	u, err := url.Parse(endpoint)
	if err != nil {
		return ""
	}
	return u.Host
}
