# Penny — first version Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans
> (the maintainer asked for few agents) to implement this plan task-by-task.
> Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A working first version of Penny: a multi-user, API-first personal
finance tracker with accounts, transactions, one-piece transfers, recurring
series that post themselves, reports net of refunds with a cash flow Sankey,
investment returns, a web interface on the approved mockups, one image, CI,
and a converter from Sure.

**Architecture:** A Go JSON API under `/api/v1` with SQLite in `backend/`, and
a React single-page app in `frontend/` that talks to it only through that API.
All calculations (balances, values, fees, schedules, reports, returns) are
pure functions in their own packages, fed by rows the store loads, so they are
tested with invented cases without a database. One image: the Go binary
serves the built frontend.

**Tech Stack:** Go 1.26 (`net/http` routing, `log/slog`, `modernc.org/sqlite`,
`golang.org/x/crypto/argon2`, `github.com/google/uuid` for UUIDv7,
`go.yaml.in/yaml/v3` for the OpenAPI source), React 19, TypeScript, Vite,
Vitest + Testing Library, React Router, TanStack Query, `openapi-typescript`
(types generated from the OpenAPI document), `d3-sankey` + `d3-shape` +
`d3-scale` (layout only; React draws the SVG), `lucide-react`,
`@fontsource-variable/geist`.

**Spec:** `docs/superpowers/specs/2026-11-30-penny-design.md`. It holds the
domain model, the report definitions, the endpoint table and the author's
calls. Read it before any task; this plan does not repeat it, it adds the
decisions the spec leaves to the builder.

**Mockups:** Doop canvas `SMC8Ficd94`, frames 1–6 (approved). Frames drawn
during this plan join them once the maintainer approves them.

## Global Constraints

- **Rule zero** (`CLAUDE.md`) outranks everything: invented data only in
  code, tests, fixtures, issues, commits, mockups and screenshots
  (`Conto corrente`, `Supermercato`, `alice` / `bob`, `penny.example.org`).
  `git diff --cached` read line by line before every commit; files staged by
  name; never `git add -A`, `git commit -a`, `git add -f`.
- Commit on `main`, Conventional Commits in English, type decided from the
  diff, trailer `Co-authored-by: Claude <noreply@anthropic.com>`. **Never
  push** unless the maintainer asks in that moment.
- Issue first: each part below has one issue, opened before its first task
  and assigned with `--add-assignee @me`; the part's last commit carries
  `Closes #<n>`.
- Everything in the repository is in English. Interface text is Italian and
  lives only in `frontend/src/i18n/it.ts`. The backend holds no interface
  text: Sankey nodes, error codes and kinds are machine names the frontend
  translates.
- Money is `int64` cents in Go, `INTEGER` in SQL, `number` (integer) in
  TypeScript. No float ever holds money. `|amount| ≤ 1_000_000_000_000`
  cents (10 billion euro) on every amount field, so every sum and every
  Modified Dietz product fits in `int64`.
- Percentages are integer **basis points** (`476` = 4.76 %), `null` when the
  denominator is ≤ 0.
- Dates are `YYYY-MM-DD` strings end to end, `civil.Date` in Go, never
  `time.Time`; in TypeScript never `new Date("YYYY-MM-DD")`. "Today" is
  `civil.Today(cfg.Location)`.
- Ids: UUIDv7 strings for every row. Lists are newest first, ordered by
  `(date DESC, id DESC)`, cursor = opaque base64url of that pair.
- Every data query has `user_id = ?` with the caller's id from the session or
  token. Every reference between rows is also a composite foreign key
  `(x_id, user_id) REFERENCES x(id, user_id)`, so the database itself refuses
  a cross-user reference. A reference to another user's row answers **404**,
  like a missing one.
- SQL only in `backend/internal/store`; nothing SQLite-only unless a comment
  says so (pragmas, `ON CONFLICT` is fine: Postgres has it).
- Logs: method, route template (`r.Pattern`), status, duration, user id.
  Never query strings, bodies, amounts, descriptions, merchants, names.
- No outbound network call from the server or the built frontend; fonts and
  icons are bundled.
- Test databases and anything that writes a lot go to `/tmp` (tmpfs):
  `t.TempDir()` with `TMPDIR` unset or `/tmp`; never `/var/tmp`, never the
  repository. A server started for a check is stopped when the check ends.
- UI checks in a browser (Playwright), with the invented demo document
  `backend/testdata/demo-export.json` loaded through `POST /api/v1/import`:
  desktop always; phone width and dark theme once those are drawn (Part 8).
- Each task: write its tests, see them fail, implement, see them pass, run
  `gofmt -l . && go vet ./... && go test ./...` (backend) or
  `npm run typecheck && npm test -- --run` (frontend), commit.

## Review Focus

1. **A body that names another user's row.** `POST /transactions` with my
   account and Bob's category id, or `POST /transfers` to Bob's account, must
   be 404 and write nothing — the path-id suite does not see body ids.
   → Task 10 `TestBodyReferencesOtherUser`, Task 11 same name.
2. **The recurring run fires twice** (startup and the daily tick together, or
   a restart mid-run) or after days of downtime: each due date is posted
   exactly once, missed ones are caught up in order. → Task 12
   `TestRunTwiceConcurrently`, `TestCatchUpAfterDowntime`.
3. **A transfer edited into another shape** (cash→cash becomes
   cash→investment, fee set to 0, payer changed): legs are rebuilt, fee
   category and cost account recomputed, no stale fee leg remains. → Task 11
   `TestTransferEditRecomputesFee`.
4. **Deleting or merging what a recurring series points at**: a deleted
   category moves the series templates with the transactions; a merged
   merchant does too; an account used by a series cannot be deleted (409
   `account_in_use`). → Task 9 `TestDeleteCategoryMovesSeries`,
   `TestMergeMerchantMovesSeries`; Task 12 `TestAccountInUseBySeries`.
5. **Around midnight in Rome** (00:30 local, still yesterday in UTC): today's
   occurrence is posted with today's date and the overview month is the
   local one. → Task 2 `TestTodayInLocation`, Task 12
   `TestRunUsesLocalToday`.

---

## File Structure

```
backend/
  go.mod                          module github.com/M4RC02U1F4A4/penny/backend
  cmd/penny/main.go               wiring, signals, scheduler start; exit 0 stop, 1 runtime, 2 config
  cmd/penny-from-sure/main.go     converter CLI (Part 10)
  internal/config/                PENNY_ variables → Config (the one list)
  internal/civil/                 Date: parse, format, add days/months (clamped), today in a zone
  internal/auth/                  argon2id, pny_ tokens, session ids, hashing
  internal/ledger/                pure: cash balance, investment value, fee rules, transfer legs
  internal/recurring/             pure due dates + Runner (posts through the store) + daily scheduler
  internal/report/                pure: summary, categories net, Sankey, net worth, returns
  internal/exportdoc/             export document v1 types + validation (shared with the converter)
  internal/sure/                  Sure export reader → exportdoc (Part 10)
  internal/store/                 *Store on SQLite: every query; migrate.go; migrations/NNNN_*.sql
  internal/api/                   handlers, middleware, problem+json, openapi.yaml (embedded)
  internal/ratelimit/             fixed-window limiter (from an earlier project)
  testdata/demo-export.json       invented demo user (mockup data: Conto corrente, Portafoglio titoli…)
frontend/
  src/api/schema.d.ts             generated by openapi-typescript, committed, checked in CI
  src/api/client.ts               fetch wrapper: cookies, problem+json → ApiError, no-store
  src/api/queries.ts              TanStack Query hooks per resource, invalidation map
  src/i18n/it.ts                  every interface string, error codes → text
  src/lib/money.ts, dates.ts, csv.ts
  src/styles/tokens.css           light + dark tokens (from the mockups), base.css
  src/components/                 AppShell, Sidebar, TopBar, Panel, CategoryPill, Amount, PeriodPicker,
                                  charts/LineChart, charts/BarChart, charts/Sankey
  src/pages/                      one file per page
Dockerfile, .dockerignore, .env.example, README.md
.github/workflows/verify.yml, release.yml; .github/scripts/next-version.sh (+ test), smoke-test.sh
```

## Decisions this plan adds to the spec

These are the builder's calls; each is visible to the maintainer in the plan.

- **Endpoints added** to the spec's table: `GET /auth/config`
  (`{"registration":"first_user"|"open"|"closed"}`), `POST /auth/register`,
  `DELETE /me` (needs the password), `POST /recurring/{id}/occurrences`
  (post by hand a due date before the series existed), `GET /healthz`
  (outside `/api/v1`).
- **Session-only routes** (403 `session_required` with a token): `PATCH /me`,
  `DELETE /me`, `POST /me/password`, `/tokens*`, `/users*`,
  `/settings/registration`. `GET /me` works with a token. A `read` token on
  any non-safe method: 403 `token_read_only`.
- **Sessions**: random 32 bytes in cookie `penny_session` (HttpOnly,
  SameSite=Strict, Secure unless `PENNY_SECURE_COOKIES=false`), stored as
  SHA-256, fixed lifetime `PENNY_SESSION_TTL` default `168h`; revoked on
  logout, on password change (all but the current one), on disable.
- **CSRF**: cookie requests with a non-safe method must send
  `Content-Type: application/json` and, when `Origin` is present, an origin
  equal to the request host; else 403 `csrf_rejected`. Bearer requests skip it.
- **Login limits**: 10 attempts per minute per client IP, 5 failures per
  15 minutes per username; 429 `rate_limited` with `Retry-After`.
- **Passwords**: argon2id (m=64 MiB, t=3, p=2), PHC string; length 10–256.
- **Tokens**: `pny_` + 43 chars base64url (32 random bytes); stored as
  SHA-256; the list shows `pny_` + first 4 + `…` + last 4; `last_used_at`
  written at most once a minute.
- **User** gets an optional `display_name` (the mockups show a capitalised
  name, not the username); empty falls back to the username. Usernames are
  case-insensitive unique (`username_key` lowercase).
- **Last administrator**: cannot be disabled, demoted or deleted (409
  `last_admin`). An administrator cannot disable themselves.
- **New users** start with the two system categories only, no default list.
- **Names**: account names unique per user; category and merchant names
  unique per user, case-insensitive (409 `name_taken`).
- **Valuation date convention**: a valuation on day D is the value at the end
  of D, flows dated D included; "flows after it" are dated > D.
- **Fee payer** must be the from or the to account (422 `fee_payer_invalid`).
  A fee leg paid by an **investment** account counts, for that account's
  return, as money taken out (so the fee is never subtracted from the return,
  as the spec requires) and reduces "Versato negli investimenti" by the same
  amount (so the cash flow still balances). Confirmed by the maintainer (2026-11-30).
- **Transaction list** collapses transfers: without an `account` filter a
  transfer is one item (`kind: "transfer"`, with the transfer embedded); with
  `account` it is that account's leg. The list response carries
  `totals {count, income, expenses}` for the whole filter, not the page.
- **Batch**: up to 1000 lines; duplicates by `external_id` are reported as
  `duplicate` and skipped; any invalid line rejects the whole batch (422 with
  `errors[].line`).
- **Recurring**: occurrences are stored only when due (≤ today); upcoming
  dates are computed. Dates before the series' `created_on` are never stored
  by the runner; `GET /recurring/{id}/occurrences?from=&to=` lists them with
  state `none` and `POST /recurring/{id}/occurrences {due_date, …}` posts one.
  Editing a series affects dates not yet stored; pending ones keep their
  template until confirmed (the confirm body may change amount and date).
- **Investment returns**: end-of-day convention; for a period from S to E,
  `CD = E − S + 1` days and a flow on day d weighs `(E − d) / CD`. The first
  year starts on the opening date (or the first flow or valuation if earlier)
  with `V0 = opening balance`, which also counts as paid in.
- **Net worth sampling**: daily up to 92 days, weekly up to 2 years, monthly
  beyond; each point is the value at the end of that day/week/month.
- **Errors**: `application/problem+json`
  `{"type":"about:blank","title","status","code","detail","errors":[{"field","code","line?"}]}`.
  Codes: `invalid_request`, `validation_failed`, `unauthorized`, `forbidden`,
  `session_required`, `token_read_only`, `csrf_rejected`, `not_found`,
  `rate_limited`, `payload_too_large`, `registration_closed`,
  `username_taken`, `name_taken`, `last_admin`, `wrong_password`,
  `account_not_empty`, `account_in_use`, `valuation_on_cash_account`,
  `valuation_date_taken`, `category_depth_exceeded`,
  `system_category_locked`, `category_not_assignable`,
  `duplicate_external_id`, `transfer_leg_read_only`,
  `transfer_same_account`, `fee_payer_invalid`, `fee_cost_not_changeable`,
  `occurrence_already_handled`, `user_not_empty`,
  `export_version_unsupported`, `internal`.
- **Body limits**: 1 MiB; 8 MiB for `/transactions/batch`; 64 MiB for
  `/import`.
- **OpenAPI** is written by hand in `backend/internal/api/openapi.yaml`,
  embedded, served as JSON; a test checks routes ↔ document both ways; the
  frontend's types are generated from it. The reference page is a small React
  page reading `/api/v1/openapi.json` (no Swagger/Redoc: they need inline
  code or remote assets).
- **Theme choice** (Aspetto: chiaro / scuro / sistema) lives in the browser
  (`localStorage`), not on the server.
- **Image**: linux/amd64 and linux/arm64 (the spec asks for both), built
  natively on GitHub's amd64 and arm64 runners and joined into one manifest.

## Parts and their issues

| Part | Issue title | Tasks |
|---|---|---|
| 1 | Backend foundation: config, store, auth, users, tokens | 1–7 |
| 2 | Accounts, valuations, categories, merchants | 8–9 |
| 3 | Transactions and transfers | 10–11 |
| 4 | Recurring series | 12 |
| 5 | Reports | 13–15 |
| 6 | Export and import, API completeness | 16–17 |
| 7 | Web interface on the approved pages | 18–26 |
| 8 | Pages still to draw (after approval) | D1–D3, 27–33 |
| 9 | Image and CI | 34 |
| 10 | Converter from Sure | 35 |

Part 8's drawings (D1–D3) run alongside Parts 1–7: they are drawn as soon as
the plan is approved, so the maintainer can approve them while the backend is
built. Their code waits for the approval; nothing else does.

---

## Part 1 — Backend foundation

### Task 1: Scaffold, configuration, README

**Files:**
- Create: `backend/go.mod`, `backend/cmd/penny/main.go`,
  `backend/internal/config/config.go`, `config_test.go`, `.env.example`,
  `README.md`
- Modify: `.gitignore` (add `*.zip`, `penny-export*.json`, `/tmp/`; keep the
  `testdata` exception), `CLAUDE.md` ("Status": code started, the design and
  this plan are the reference)

**Interfaces:**
- Produces: `config.Load(getenv func(string) string) (Config, error)`;
  `Config{Listen string; DBPath string; Location *time.Location;
  RecurringAt struct{Hour, Minute int}; SecureCookies bool;
  ClientIPHeader string; SessionTTL time.Duration; StaticDir string;
  LogLevel slog.Level}`.

| Variable | Default |
|---|---|
| `PENNY_LISTEN` | `:8080` |
| `PENNY_DB_PATH` | `penny.db` |
| `PENNY_TIMEZONE` | `Europe/Rome` |
| `PENNY_RECURRING_TIME` | `06:00` |
| `PENNY_SECURE_COOKIES` | `true` |
| `PENNY_CLIENT_IP_HEADER` | empty (connection address) |
| `PENNY_SESSION_TTL` | `168h` |
| `PENNY_STATIC_DIR` | empty (API only) |
| `PENNY_LOG_LEVEL` | `info` |

- [ ] Tests: `TestLoadDefaults` (every default above), `TestLoadInvalid`
  (table: `PENNY_TIMEZONE=Mars/Base`, `PENNY_RECURRING_TIME=25:00`,
  `PENNY_SESSION_TTL=-1h`, `PENNY_SECURE_COOKIES=maybe`,
  `PENNY_LOG_LEVEL=loud` → error naming the variable).
- [ ] Implement; `main.go` exits 2 on a config error, prints only the
  variable name and the reason.
- [ ] README: what Penny is, configuration table (same as above), how to
  run backend and frontend in development, rule zero in one line.
- [ ] Commit `chore: scaffold the backend with its configuration`.

### Task 2: Calendar dates

**Files:** Create `backend/internal/civil/date.go`, `date_test.go`

**Interfaces:**
- Produces: `type Date int32` (days since 1970-01-01);
  `Parse(s string) (Date, error)`; `MustParse(s string) Date`;
  `(Date) String() string`; `MarshalJSON` / `UnmarshalJSON` /
  `Scan` / `Value` (stored as `TEXT 'YYYY-MM-DD'`);
  `(Date) AddDays(n int) Date`; `(Date) AddMonths(n int, anchorDay int) Date`
  (keeps `anchorDay`, clamped to the month's last day);
  `(Date) YMD() (int, time.Month, int)`; `DaysBetween(a, b Date) int`;
  `Today(loc *time.Location, now time.Time) Date`;
  `StartOfMonth`, `EndOfMonth`, `StartOfYear`, `EndOfYear`.

- [ ] Tests: `TestParse` (rejects `2026-02-30`, `2026-2-1`, `26-01-01`);
  `TestAddMonthsClamped` (`2026-01-31` +1 anchor 31 → `2026-02-28`, +2 →
  `2026-03-31`; `2028-01-31` +1 → `2028-02-29`); `TestTodayInLocation`
  (`2026-11-30T23:30:00Z` in `Europe/Rome` → `2026-12-01`);
  `TestJSONRoundTrip`.
- [ ] Implement, pass, commit `feat: add calendar dates without time zones`.

### Task 3: Store and schema

**Files:** Create `backend/internal/store/store.go`, `migrate.go`
(adapted from an earlier project), `migrations/0001_init.sql`, `store_test.go`

**Interfaces:**
- Produces: `store.Open(ctx, path string) (*Store, error)` (WAL,
  `foreign_keys=ON`, `busy_timeout=5000`, one writer connection);
  `(*Store) Close() error`; `(*Store) Tx(ctx, fn func(*Tx) error) error`;
  `store.ErrNotFound`; `type Conflict struct{ Code string }` (error);
  `store.NewID() string` (UUIDv7).
- Schema (all tables have `id TEXT PRIMARY KEY`; all but `users`/`settings`
  have `user_id` and `UNIQUE(id, user_id)` for composite keys):
  `users(username, username_key UNIQUE, display_name, email, password_hash,
  role, disabled, created_at, last_login_at)`,
  `sessions(token_hash PK, user_id, created_at, expires_at)`,
  `api_tokens(name, scope, token_hash UNIQUE, hint, created_at,
  last_used_at)`, `settings(key PK, value)`,
  `accounts(name, kind, subtype, color, icon, opening_date,
  opening_balance, archived, sort_order; UNIQUE(user_id, name))`,
  `valuations(account_id, date, value; UNIQUE(account_id, date))`,
  `categories(name, name_key, color, icon, parent_id, system_key,
  sort_order; UNIQUE(user_id, name_key), UNIQUE(user_id, system_key))`,
  `merchants(name, name_key; UNIQUE(user_id, name_key))`,
  `transfers(from_account_id, to_account_id, date, amount, fee,
  fee_account_id, fee_cost_account_id, fee_category_id, note, external_id;
  UNIQUE(user_id, external_id))`,
  `transactions(account_id, date, amount, description, category_id,
  merchant_id, note, needs_review, external_id, transfer_id, leg
  ('out'|'in'|'fee'|NULL), created_at, updated_at;
  UNIQUE(user_id, external_id))`,
  `series(kind, account_id, to_account_id, amount, fee, fee_account_id,
  description, category_id, merchant_id, note, every_n, unit, anchor_date,
  start_date, end_date, active, auto_post, created_on)`,
  `occurrences(series_id, due_date, state, transaction_id, transfer_id;
  UNIQUE(series_id, due_date))`.
  Indexes: `transactions(user_id, date DESC, id DESC)`,
  `transactions(user_id, account_id, date)`, `transactions(transfer_id)`,
  `transactions(user_id, category_id)`, `valuations(account_id, date)`.
  `ON DELETE CASCADE` from `users` to everything; between data rows no
  cascade (the store moves or refuses explicitly).

- [ ] Tests: `TestMigrateTwice` (second run applies 0);
  `TestCompositeKeyRefusesOtherUser` (insert a transaction with alice's id
  and bob's `account_id` → FK error); `TestDeleteUserCascades`.
- [ ] Implement, pass, commit `feat: add the SQLite store and the schema`.

### Task 4: Credentials

**Files:** Create `backend/internal/auth/password.go`, `token.go`,
`auth_test.go`

**Interfaces:**
- Produces: `HashPassword(pw string) (string, error)`;
  `VerifyPassword(hash, pw string) (bool, error)` (constant time; also
  returns true for a dummy hash run on unknown users so timing does not
  reveal them: `DummyVerify(pw string)`); `NewAPIToken() (plain, hash,
  hint string)`; `NewSessionToken() (plain, hash string)`;
  `HashToken(plain string) string` (hex SHA-256); `TokenPrefix = "pny_"`.

- [ ] Tests: `TestPasswordRoundTrip`, `TestWrongPassword`,
  `TestHashIsPHC` (`$argon2id$v=19$m=65536,t=3,p=2$`),
  `TestAPITokenShape` (prefix `pny_`, 47 chars, hint `pny_xxxx…yyyy`).
- [ ] Implement, pass, commit `feat: add password hashing and API tokens`.

### Task 5: HTTP skeleton

**Files:** Create `backend/internal/api/api.go`, `middleware.go`,
`problem.go`, `json.go`, `authn.go`, `openapi.go`, `openapi.yaml`,
`static.go`, `api_test.go`, `middleware_test.go`, `openapi_test.go`,
`testhelpers_test.go`; `backend/internal/ratelimit/` (from an earlier project)

**Interfaces:**
- Produces: `api.New(Options) http.Handler` with
  `Options{Store *store.Store; Config config.Config; Logger *slog.Logger;
  Now func() time.Time}`; route registration
  `a.route(method, pattern string, access Access, h handlerFunc)` where
  `Access` is `Public | Session | Data` (Data = session or token, read
  scope only for safe methods); `type handlerFunc func(w, r, c *Caller) error`;
  `Caller{UserID string; Role string; ViaToken bool; Scope string}`;
  `problem(status int, code, detail string, fields ...FieldError) error`;
  `decode(r, &dst) error` (strict: unknown fields → 400 `invalid_request`).
  Test helper `newTestServer(t) *testServer` with `register(username)`,
  `login`, `token(scope)`, `do(method, path, body, as)`.
- Middleware order: recover → request log → security headers
  (`Content-Security-Policy: default-src 'self'; img-src 'self' data:;
  style-src 'self'; script-src 'self'; frame-ancestors 'none'`,
  `X-Content-Type-Options`, `Referrer-Policy: no-referrer`) →
  `Cache-Control: no-store` on `/api/` → body limit → authentication → CSRF.

- [ ] Tests: `TestNoStoreOnEveryAPIResponse` (incl. 404 and 401);
  `TestSecurityHeaders`; `TestUnknownRouteIsProblemJSON`;
  `TestLogsCarryNoQueryOrBody` (request
  `GET /api/v1/transactions?q=Supermercato` → the log line has
  `/api/v1/transactions` and no `Supermercato`);
  `TestOpenAPIMatchesRoutes` (every registered route is in the document and
  every documented operation is registered); `TestHealthz`;
  `TestStaticFallsBackToIndex` (unknown non-API path → `index.html`).
- [ ] Implement, pass, commit `feat: add the HTTP skeleton with problem
  responses and the OpenAPI document`.

### Task 6: Users, sessions, registration

**Files:** Create `backend/internal/api/auth.go`, `users.go`,
`auth_test.go`, `users_test.go`; `backend/internal/store/users.go`,
`sessions.go`

**Interfaces:**
- Consumes: Task 4, Task 5.
- Produces routes: `GET /auth/config`, `POST /auth/register`,
  `POST /auth/login`, `POST /auth/logout`, `GET/PATCH/DELETE /me`,
  `POST /me/password`, `GET/POST /users`, `PATCH/DELETE /users/{id}`,
  `GET/PATCH /settings/registration`. Store: `CreateUser(ctx, in
  NewUser) (User, error)` (also creates the system categories
  `investment_fees` "Spese di gestione" and `fees` "Commissioni" in the same
  transaction), `UserByUsername`, `CreateSession`, `SessionUser`,
  `DeleteSessions(userID, except string)`.
- User JSON: `{id, username, display_name, email, role, disabled,
  created_at, last_login_at}`; never the hash.

- [ ] Tests: `TestFirstUserIsAdmin` (config says `first_user`, register →
  role `admin`, config then `closed`); `TestRegisterClosed` (403
  `registration_closed`); `TestRegisterOpen`; `TestLoginWrongPassword`
  (401 `unauthorized`, same body as unknown user);
  `TestLoginRateLimitPerUser` (6th failure → 429 with `Retry-After`);
  `TestDisabledUserCannotLoginAndLosesSessions`;
  `TestPasswordChangeRevokesOtherSessions`; `TestLastAdmin` (demote, disable,
  delete → 409 `last_admin`); `TestUserRoutesNeedAdmin` (403 `forbidden`);
  `TestAdminCannotReadUserData` (the admin's `GET /users` returns no
  balances or counts; no route takes a user id other than `/users/{id}`);
  `TestDeleteMeNeedsPassword`; `TestNewUserHasSystemCategories`.
- [ ] Implement, add the routes to `openapi.yaml`, pass, commit
  `feat: add users, sessions and registration`.

### Task 7: API tokens

**Files:** Create `backend/internal/api/tokens.go`, `tokens_test.go`;
`backend/internal/store/tokens.go`

**Interfaces:**
- Produces routes `GET/POST /tokens`, `DELETE /tokens/{id}`; POST returns
  `{id, name, scope, hint, created_at, token}` (`token` only here).

- [ ] Tests: `TestTokenShownOnce` (GET list has no `token` field and the DB
  holds only the hash); `TestReadTokenRefusesWrites` (POST `/accounts` with
  a `read` token → 403 `token_read_only`); `TestTokenCannotManageTokens`
  (403 `session_required`); `TestRevokedToken` (401);
  `TestLastUsedResolution` (two calls in the same minute → one write).
- [ ] Implement, pass, commit `feat: add API tokens with read and
  read-write scopes` with `Closes #<part 1>`.

## Part 2 — Accounts, categories, merchants

### Task 8: Accounts, valuations, values, cross-user suite

**Files:** Create `backend/internal/ledger/value.go`, `value_test.go`;
`backend/internal/store/accounts.go`; `backend/internal/api/accounts.go`,
`accounts_test.go`, `crossuser_test.go`

**Interfaces:**
- Produces (pure): `type Flow struct{ Date civil.Date; Amount int64 }`;
  `type Valuation struct{ Date civil.Date; Value int64 }`;
  `CashBalance(opening int64, flows []Flow, on civil.Date) int64`;
  `InvestmentValue(opening int64, vals []Valuation, flows []Flow,
  on civil.Date) (value int64, last *civil.Date)`.
- Routes: `GET/POST /accounts`, `GET/PATCH/DELETE /accounts/{id}`,
  `GET/POST /accounts/{id}/valuations`, `PATCH/DELETE /valuations/{id}`.
  Account JSON adds `balance` (value today) and `last_valuation_date`.
  `GET /accounts?archived=true` includes archived ones (default: no).
- Cross-user harness: `crossUserCases` — one entry per route with an `{id}`,
  filled with **bob's** ids and called as **alice**, expecting 404 and no
  change in bob's data. `TestEveryIDRouteHasCrossUserCase` fails when a
  route with `{id}` has no entry, so later tasks must add theirs.

- [ ] Tests (ledger): `TestCashBalance` (opening 100000, flows −2000 on
  `2026-11-02` and +500 on `2026-11-10`; on `2026-11-05` → 98000);
  `TestInvestmentValueDepositShowsAtOnce` (valuation 1000000 on
  `2026-10-31`, deposit 50000 on `2026-11-15` → 1050000 on `2026-11-15`);
  `TestValuationResets` (then valuation 1040000 on `2026-11-30` → 1040000);
  `TestFlowOnValuationDayIsIncluded`; `TestBeforeFirstValuation` (opening
  200000 + flows).
- [ ] Tests (API): `TestDeleteAccountWithTransactions` (409
  `account_not_empty`), `TestDeleteEmptyAccount`,
  `TestValuationOnCashAccount` (422 `valuation_on_cash_account`),
  `TestValuationSameDate` (409 `valuation_date_taken`),
  `TestArchivedHiddenByDefault`, `TestSubtypeMustMatchKind` (422),
  plus the cross-user cases for these routes.
- [ ] Implement, pass, commit `feat: add accounts and valuations`.

### Task 9: Categories and merchants

**Files:** Create `backend/internal/store/categories.go`, `merchants.go`;
`backend/internal/api/categories.go`, `merchants.go`, tests

**Interfaces:**
- Routes: `GET/POST /categories`, `PATCH /categories/{id}`,
  `POST /categories/{id}/delete` (`{"move_to": "<id>"|null}`),
  `GET/POST /merchants`, `PATCH /merchants/{id}`,
  `POST /merchants/{id}/merge` (`{"into": "<id>"}`). Category JSON:
  `{id, name, color, icon, parent_id, system_key, sort_order,
  transaction_count, last_used}`; merchant JSON adds `transaction_count`.
- Produces for Task 10: `store.ResolveMerchant(tx, userID, name string)
  (id string, err error)` (find by `name_key` or create).

- [ ] Tests: `TestCategoryDepthExceeded` (child under a child, or a parent
  with children moved under another → 422 `category_depth_exceeded`);
  `TestSystemCategoryLocked` (rename, delete, set parent, add child → 409
  `system_category_locked`; colour, icon, order → 200);
  `TestDeleteCategoryMovesTransactions` (parent with two children, 3
  transactions, `move_to` X → all 3 in X, children gone);
  `TestDeleteCategoryToNone` (→ uncategorised and `needs_review` unchanged);
  `TestDeleteCategoryMovesSeries`; `TestCategoryNameTaken`
  (`spesa` vs `Spesa` → 409 `name_taken`); `TestMergeMerchants`
  (`Pizzeria Il Forno` into `Il Forno` → transactions moved, source gone);
  `TestMergeMerchantMovesSeries`; cross-user cases.
- [ ] Implement, pass, commit `feat: add categories with system categories,
  and merchants` with `Closes #<part 2>`.

## Part 3 — Transactions and transfers

### Task 10: Transactions

**Files:** Create `backend/internal/store/transactions.go`;
`backend/internal/api/transactions.go`, `transactions_test.go`

**Interfaces:**
- Routes: `GET/POST /transactions`, `GET/PATCH/DELETE /transactions/{id}`,
  `POST /transactions/batch`.
- Input: `{account_id, date, amount, description, category_id?,
  merchant_id? | merchant?: "name", note?, needs_review?, external_id?}`.
  Output adds `kind` (`expense`|`income`|`transfer`), `transfer_id`, `leg`,
  and for collapsed transfers `transfer {…}` (Task 11 shape).
- Filters: `account`, `category` (includes children; `none` =
  uncategorised), `merchant`, `from`, `to`, `needs_review`, `kind`, `q`
  (case-insensitive `LIKE` on description, merchant name, note), `limit`
  (1–200, default 50), `cursor`.
- `needs_review`: set when created without a category unless the body says
  `false`; any PATCH from the interface sends `needs_review: false`
  explicitly (the API itself does not guess the client).

- [ ] Tests: `TestCreateWithoutCategoryNeedsReview`;
  `TestMerchantByNameCreatedOnce` (two POSTs with `merchant:
  "Supermercato"` → one merchant); `TestDuplicateExternalID` (409
  `duplicate_external_id`); `TestBatchAllOrNothing` (3 lines, the 2nd with
  a bad date → 422 with `errors[0].line == 1`, nothing written);
  `TestBatchReportsDuplicates`; `TestFilterCategoryIncludesChildren`;
  `TestFilterQ` (matches note and merchant name); `TestPaginationStable`
  (120 invented transactions on 5 dates, pages of 50 → 120 distinct ids in
  order); `TestTotalsCoverWholeFilter`; `TestCannotUseInvestmentFees` (422
  `category_not_assignable`); `TestBodyReferencesOtherUser` (bob's
  category, merchant or account id in alice's body → 404, nothing written);
  `TestAmountLimits` (`1000000000001` → 422); cross-user cases.
- [ ] Implement, pass, commit `feat: add transactions with filters and a
  batch endpoint`.

### Task 11: Transfers and fees

**Files:** Create `backend/internal/ledger/transfer.go`, `transfer_test.go`;
`backend/internal/store/transfers.go`; `backend/internal/api/transfers.go`,
`transfers_test.go`

**Interfaces:**
- Produces (pure): `type Kind string` (`cash`, `investment`);
  `type TransferInput struct{ From, To string; FromKind, ToKind Kind;
  Date civil.Date; Amount, Fee int64; FeePayer, FeeCostOverride,
  FeeCategory string }`;
  `type Leg struct{ AccountID string; Amount int64; Leg string;
  CategorySystemKey, CategoryID string }`;
  `type FeeCost struct{ CostAccountID string; SystemKey string }`;
  `BuildLegs(in TransferInput) (legs []Leg, cost *FeeCost, err error)`.
- Rules (spec "Transfers"): out leg `−amount` on from, in leg `+amount` on
  to, fee leg `−fee` on the payer when `fee > 0`. Fee category: any
  investment involved → system `investment_fees`, cost account = the
  investment (inv→inv: the receiving one unless `fee_cost_account_id` names
  the other); cash→cash → `fee_category_id` or system `fees`, no cost
  account. `fee_cost_account_id` outside inv→inv → 422
  `fee_cost_not_changeable`.
- Routes: `GET/POST /transfers`, `GET/PATCH/DELETE /transfers/{id}`.
  JSON: `{id, from_account_id, to_account_id, date, amount, fee,
  fee_account_id, fee_cost_account_id, fee_category_id, note, external_id,
  leg_ids}`.

- [ ] Tests (ledger), table `TestBuildLegs`: cash→cash fee 150 → fee leg
  `fees`; cash→inv fee 295 → `investment_fees`, cost = inv; inv→cash →
  cost = inv; inv→inv → cost = to; inv→inv with override = from; cash→cash
  with override → `fee_cost_not_changeable`; same account →
  `transfer_same_account`; amount 0 → error; payer neither side →
  `fee_payer_invalid`; fee 0 → two legs.
- [ ] Tests (API): `TestLegsAreReadOnly` (PATCH/DELETE a leg via
  `/transactions/{id}` → 409 `transfer_leg_read_only`);
  `TestTransferEditRecomputesFee` (cash→cash fee 100 → edit to cash→inv fee
  0: fee leg gone, legs rebuilt, `leg_ids` changed or kept consistently);
  `TestDeleteTransferRemovesAllLegs`; `TestTransferAppearsOnceInList`;
  `TestTransferLegWithAccountFilter`; `TestBodyReferencesOtherUser`
  (bob's to-account → 404); cross-user cases.
- [ ] Implement, pass, commit `feat: add transfers as one operation with
  their fee rules` with `Closes #<part 3>`.

## Part 4 — Recurring series

### Task 12: Schedules, runner, endpoints

**Files:** Create `backend/internal/recurring/schedule.go`, `runner.go`,
`scheduler.go`, tests; `backend/internal/store/series.go`;
`backend/internal/api/recurring.go`, `recurring_test.go`; wire the
scheduler in `cmd/penny/main.go`

**Interfaces:**
- Produces (pure): `type Schedule struct{ EveryN int; Unit string
  ("day"|"week"|"month"|"year"); Anchor, Start civil.Date; End *civil.Date }`;
  `DueDates(s Schedule, from, to civil.Date) []civil.Date` (monthly and
  yearly keep the anchor's day, clamped); `Next(s Schedule, after
  civil.Date) *civil.Date`.
- `Runner{Store *store.Store; Loc *time.Location; Now func() time.Time}`;
  `(*Runner) RunOnce(ctx) (posted, pending int, err error)`: for each active
  series of every user, due dates from `max(start, created_on, last stored
  + 1)` to today; inserts the occurrence and its transaction/transfer in one
  transaction, `ON CONFLICT (series_id, due_date) DO NOTHING` decides who
  posts. `Scheduler.Start(ctx)`: `RunOnce` at start, then daily at
  `PENNY_RECURRING_TIME` in the zone.
- Routes: `GET/POST /recurring`, `GET/PATCH/DELETE /recurring/{id}`,
  `GET /recurring/{id}/occurrences?from=&to=`,
  `POST /recurring/{id}/occurrences`, `POST /occurrences/{id}/confirm`
  (`{date?, amount?, fee?}`), `POST /occurrences/{id}/skip`. Series JSON
  adds `next_due` and `pending_count`.

- [ ] Tests (schedule): `TestMonthlyKeepsAnchorDay` (anchor `2026-01-31`:
  `02-28`, `03-31`, `04-30`); `TestEveryTwoWeeks`; `TestYearlyLeapDay`
  (anchor `2028-02-29` → `2029-02-28`, `2032-02-29`); `TestEndDate`.
- [ ] Tests (runner, store in `t.TempDir()`, clock injected):
  `TestAutoPostPosts`; `TestManualStaysPending`;
  `TestNeverBeforeCreation` (series created `2026-11-30` with start
  `2026-09-01` → nothing stored; occurrences list shows `09-01`, `10-01`,
  `11-01` with state `none`); `TestPostPastDateByHand`;
  `TestRunTwiceConcurrently` (two `RunOnce` in goroutines → one posting per
  date); `TestCatchUpAfterDowntime` (clock jumps 3 months → 3 postings, in
  date order); `TestRunUsesLocalToday` (`2026-11-30T23:30Z`, series due
  `2026-12-01` → posted dated `2026-12-01`); `TestPausedSeriesStops`;
  `TestConfirmWithChanges` (amount and date changed → transaction carries
  them; `due_date` unchanged); `TestSkip`; `TestConfirmTwice` (409
  `occurrence_already_handled`); `TestDeleteSeriesKeepsPosted`;
  `TestTransferSeriesPostsTransferWithFee`; `TestAccountInUseBySeries`;
  cross-user cases.
- [ ] Implement, pass, commit `feat: add recurring series that post
  themselves` with `Closes #<part 4>`.

## Part 5 — Reports

All report functions are pure, in `backend/internal/report`, over one input
the store loads per request:

```go
type Data struct {
    Accounts     []Account     // id, kind, opening_date, opening_balance, archived
    Categories   []Category    // id, parent_id, system_key
    Transactions []Txn         // account, date, amount, category, transfer_id, leg
    Transfers    []Transfer    // from, to, amount, fee, fee_account, fee_cost_account, date
    Valuations   []Valuation   // account, date, value
}
type Period struct{ From, To civil.Date }
```

`store.LoadReportData(ctx, userID string, to civil.Date) (report.Data, error)`
loads everything up to `to` (values need the whole history).

### Task 13: Summary and categories

**Files:** Create `backend/internal/report/data.go`, `summary.go`,
`categories.go`, tests; `backend/internal/store/reportdata.go`;
`backend/internal/api/reports.go`, `reports_test.go`

**Interfaces:**
- `Summary(l Data, p Period) SummaryResult{Income, Expenses, Invested,
  PutAside, LeftOver int64; PutAsideBP *int}` — `Expenses` positive;
  `PutAside = Income − Expenses`; `LeftOver = PutAside − Invested`.
- `Categories(l Data, p Period, by string ("month"|"year"|"none"))
  []CategoryRow{CategoryID *string; ParentID *string; Buckets
  []Bucket{Start civil.Date; Net int64}; Net int64}` — parents include
  children; `CategoryID == nil` is "Senza categoria".
- Routes: `GET /reports/summary?from=&to=`,
  `GET /reports/categories?from=&to=&by=` (both with optional `account`).

- [ ] Tests (invented ledger, November 2026): `TestRefundNetsExpense`
  (Abbonamenti −2399 and refund +1199 → net −1200, income untouched);
  `TestParentIncludesChildren`; `TestUncategorisedGroup`;
  `TestInvestmentAccountTransactionsExcluded` (a dividend +4500 on
  Portafoglio titoli is not income); `TestFeeLegsAreExpenses` (cash→inv fee
  295 in Spese di gestione, cash→cash fee 150 in Commissioni);
  `TestInvestedNetOfWithdrawals` (40000 in, 10000 back → 30000, fees
  excluded); `TestFeePaidByInvestmentReducesInvested` (cash→pension 10000,
  fee 200 paid by pension → invested 9800, expense 200);
  `TestArchivedAccountsIncluded`; `TestSummaryAddsUp` (income − expenses −
  invested == left over).
- [ ] Implement, pass, commit `feat: add the summary and category reports`.

### Task 14: Cash flow Sankey

**Files:** Create `backend/internal/report/cashflow.go`, `cashflow_test.go`;
extend `api/reports.go`

**Interfaces:**
- `Cashflow(l Data, p Period) Sankey{Nodes []Node; Links []Link}`;
  `Node{ID string; Kind string; CategoryID *string; Column int; Value
  int64}` with kinds `income_leaf`, `income_total`, `expense_parent`,
  `expense_leaf`, `other_of_parent`, `uncategorised`, `invested`,
  `left_over`, `from_savings`, `from_investments`;
  `Link{Source, Target string; Value int64}`.
- Route: `GET /reports/cashflow?from=&to=`.

- [ ] Tests: `TestLeafNetting` (Spesa −5000 with refunds +7000 → income
  leaf 2000 under Cibo); `TestOtherOfParent` (Cibo own −1000 plus Ristoranti
  −3000 → leaves Ristoranti and "other of Cibo");
  `TestSingleLeafParentHasNoColumn4`; `TestZeroLeafDropped`;
  `TestNegativeLeftOverBecomesFromSavings`;
  `TestNetWithdrawalBecomesFromInvestments`; `TestEveryNodeBalances`
  (property test: 200 seeded random invented ledgers, for every node Σ in ==
  Σ out except sources and sinks, all link values > 0).
- [ ] Implement, pass, commit `feat: add the cash flow Sankey report`.

### Task 15: Net worth and investment returns

**Files:** Create `backend/internal/report/networth.go`, `returns.go`,
tests; extend `api/reports.go`

**Interfaces:**
- `NetWorth(l Data, p Period) []Point{Date civil.Date; Value int64}`
  (sampling per "Decisions").
- `Returns(l Data, accountID string, today civil.Date) AccountReturn{
  Years []YearReturn{Year int; From, To civil.Date; StartValue, NetPaidIn,
  EndValue, Gain int64; ReturnBP *int; Fees int64; LastValuation
  *civil.Date}; Total TotalReturn{NetPaidIn, Value, Gain int64; ReturnBP
  *int; Fees int64}}`.
- Routes: `GET /reports/net-worth?from=&to=`,
  `GET /reports/investments?account=` (no account: every investment account,
  archived included).

- [ ] Tests: `TestModifiedDietz` (2025: V0 1000000, deposit 100000 on
  `2025-07-01`, V1 1150000 → gain 50000, `ReturnBP == 476`);
  `TestDecemberDepositWeighsLess` (same deposit on `2025-12-01` → 496);
  `TestFirstYearStartsAtOpening` (opened `2024-09-10` with opening 0, paid
  in 1200000, value 1248000 → gain 48000); `TestOpeningCountsAsPaidIn`
  (opening 500000, no flows, valuation 500000 → gain 0);
  `TestGainFollowsValuations` (last 2025 valuation in October → 2025 row
  `LastValuation == 2025-10-31`, Nov–Dec change lands in 2026);
  `TestFeesNotSubtracted` (cash→inv fee 295 paid by cash: gain unchanged,
  `Fees == 295`); `TestFeePaidByInvestmentNotSubtracted`;
  `TestDividendIsGain`; `TestTotalRow`; `TestZeroDenominatorIsNull`;
  `TestNetWorthIncludesArchived`; `TestNetWorthSampling` (31 days → 31
  points, 1 year → weekly points, `2024-01-01`–`2026-12-31` → 36 points).
- [ ] Implement, pass, commit `feat: add net worth and investment returns`
  with `Closes #<part 5>`.

## Part 6 — Export, import, completeness

### Task 16: Export document and import

**Files:** Create `backend/internal/exportdoc/doc.go`, `doc_test.go`;
`backend/internal/store/exportimport.go`; `backend/internal/api/data.go`,
`data_test.go`; `backend/testdata/demo-export.json`

**Interfaces:**
- `exportdoc.Document{Format "penny"; Version 1; ExportedAt string;
  Accounts, Valuations, Categories, Merchants, Transactions, Transfers,
  Series, Occurrences []…}`; every row has `key` (`account-1`,
  `category-3`, …) and references use keys; system categories carry
  `system_key` and are matched, not created. `exportdoc.Validate(d)
  []FieldError` (dangling keys, depth, kinds).
- Routes: `GET /export` (attachment `penny-export-YYYY-MM-DD.json`),
  `POST /import` (empty user only: no accounts, merchants, series, and only
  system categories; else 409 `user_not_empty`; version ≠ 1 → 422
  `export_version_unsupported`).
- `demo-export.json`: an invented user matching the mockups (Conto
  corrente, Carta di credito, Contanti, Portafoglio titoli, Fondo pensione,
  Conto deposito; the categories of frame 4; ~14 months of invented
  movements with round amounts). Generated once by a small Go test helper
  from code (seeded), never from any real file.

- [ ] Tests: `TestRoundTrip` (demo → import into a new user → export →
  equal ignoring `exported_at`); `TestImportIntoNonEmptyUser`;
  `TestImportUnknownVersion`; `TestImportDanglingKey` (422, nothing
  written); `TestImportIsAtomic`.
- [ ] Implement, pass, commit `feat: add export and import of a whole
  user`.

### Task 17: API completeness

**Files:** Modify `backend/internal/api/openapi.yaml`, `crossuser_test.go`,
`openapi_test.go`

- [ ] Tests: `TestEveryOperationHasExamples` (every operation has a
  response schema and an invented example); `TestErrorCodesDocumented`
  (every code constant appears in the document's `Problem` schema enum);
  re-run `TestEveryIDRouteHasCrossUserCase` and
  `TestOpenAPIMatchesRoutes` green across all routes.
- [ ] Commit `docs: complete the OpenAPI document` with
  `Closes #<part 6>`.

## Part 7 — Web interface on the approved pages

Every page follows its frame on `SMC8Ficd94` (re-read with `get_frame` before
the task). Styles are plain CSS with tokens; light and dark token sets exist
from Task 18, dark is checked once D3 is approved. Each task ends with a
desktop check in the browser on the demo user, server and Vite stopped
afterwards.

### Task 18: Frontend scaffold

**Files:** Create `frontend/package.json`, `vite.config.ts` (proxy `/api` to
`:8080`), `tsconfig.json`, `index.html`, `src/main.tsx`, `src/App.tsx`,
`src/api/client.ts`, `src/api/schema.d.ts`, `src/api/queries.ts`,
`src/i18n/it.ts`, `src/lib/money.ts`, `src/lib/dates.ts`, `src/lib/csv.ts`,
`src/styles/tokens.css`, `src/styles/base.css`, tests

**Interfaces:**
- `formatCents(c: number, opts?: {sign?: boolean; currency?: boolean}):
  string`; `parseEuro(s: string): number | null` (cents);
  `formatDate`, `formatDayHeading` ("Sabato 29 novembre"), `monthLabel`;
  `api<T>(method, path, body?)`, `class ApiError {status; code; fields}`;
  `toCSV(rows: string[][]): string`.
- Scripts: `gen:api` (openapi-typescript from `../backend/internal/api/openapi.yaml`),
  `typecheck`, `test`, `build`.

- [ ] Tests: `formatCents(-174235) === "−1.742,35"` (U+2212),
  `formatCents(286000, {sign: true}) === "+2.860,00"`,
  `formatCents(4424399, {currency: true}) === "44.243,99 €"`;
  `parseEuro("1.234,5") === 123450`, `parseEuro("12,345") === null`;
  `formatDayHeading("2026-11-29") === "Sabato 29 novembre"` in any
  `TZ`; `toCSV` quotes `;` and `"`; `ApiError` from a problem body.
- [ ] Implement, pass, commit `chore: scaffold the frontend`.

### Task 19: App shell and login

Needs D1's login frame approved. **Files:** `src/components/AppShell.tsx`,
`Sidebar.tsx`, `TopBar.tsx`, `Panel.tsx`, `src/pages/LoginPage.tsx`, tests.
- Sidebar per frame 1: sections, "N da rivedere", accounts grouped Liquidità
  / Investimenti with totals, archived hidden, Organizza with counts, user
  footer; `/login` with first-user and open-registration variants.
- [ ] Tests: unauthenticated → `/login`; `first_user` shows the create form;
  review counter from `GET /transactions?needs_review=true&limit=1` totals.
- [ ] Commit `feat: add the app shell and the login page`.

### Task 20: Panoramica (frame 1)

`src/pages/OverviewPage.tsx`, `components/charts/LineChart.tsx`. Net worth
with 1M/6M/1A/Tutto, month box (Entrate, Uscite al netto dei rimborsi, Messo
da parte with the invested part), Spese per categoria, Prossime ricorrenze,
Ultimi movimenti.
- [ ] Tests: the month box shows summary values; categories sorted by
  expense; a refund-heavy category shows "X spesi − Y rimborsati".
- [ ] Commit `feat: add the overview page`.

### Task 21: Movimenti (frame 2) and the panels

`src/pages/TransactionsPage.tsx`, `components/TransactionPanel.tsx`,
`TransferPanel.tsx`. Day groups with day totals, filters (conto, categoria,
tipo, search), infinite list on the cursor, "da rivedere" badge, transfer
row `A → B`, side panel; "Nuovo movimento" opens the panel. The
expense/income panel follows the transfer panel's pattern until D2 draws it
(then adjusted).
- [ ] Tests: a transfer renders one row; saving a transaction sends
  `needs_review: false`; a 409 `transfer_leg_read_only` never happens from
  the UI (legs open the transfer panel); "Commissione a carico di" appears
  only for inv→inv.
- [ ] Commit `feat: add the transactions page with transaction and transfer
  panels`.

### Task 22: Investimenti (frame 3)

`src/pages/InvestmentsPage.tsx`, `components/charts/BarChart.tsx`. Tabs per
account, five boxes (Valore attuale, Versato in totale, Guadagno totale,
Spese di gestione, Quest'anno), yearly bars, table with the total row,
"Aggiorna valore", "Nuovo versamento" (transfer panel preset to an
investment).
- [ ] Tests: basis points render as "+4,8%"; `null` renders "—"; the year
  row shows "fino al 27 nov" from `LastValuation`.
- [ ] Commit `feat: add the investments page`.

### Task 23: Categorie (frame 4)

`src/pages/CategoriesPage.tsx`, `components/CategoryPanel.tsx`. Tree with
drag reorder, counts, Netto <year>, Ultimo uso, "automatica" badge with
read-only name, panel with colours, icons, subcategories, "Sposta i N
movimenti in…" on delete.
- [ ] Tests: a system category's name field is read-only and has no
  delete; deleting asks for the target.
- [ ] Commit `feat: add the categories page`.

### Task 24: Resoconti — Flusso di cassa (frame 5)

`src/pages/ReportsPage.tsx`, `components/charts/Sankey.tsx` (d3-sankey
layout of the API's nodes/links; node labels from `it.ts` by kind),
period picker, four boxes, "Esporta CSV" of the shown data. The other three
tabs follow D2.
- [ ] Tests: node kinds map to "Entrate", "Versato negli investimenti",
  "Rimasto sui conti", "Preso dai risparmi"; CSV has one row per link.
- [ ] Commit `feat: add the cash flow report page`.

### Task 25: Impostazioni (frame 6)

`src/pages/SettingsPage.tsx`: Utenti (admin only: roles, disable, reset
password, Registrazione libera), Accesso alle API (list, create showing the
token once, revoke; read-only / read-write badges; prefix `pny_`), Aspetto
(chiaro / scuro / sistema). Profilo and Importa ed esporta follow D2.
- [ ] Tests: the Utenti entry is hidden for non-admins; the new token is
  shown once and gone after closing.
- [ ] Commit `feat: add the settings page`.

### Task 26: API reference page

`src/pages/ApiDocsPage.tsx` at `/impostazioni/api/documentazione`: groups by
tag, method, path, summary, parameters, schemas and examples from
`/api/v1/openapi.json`.
- [ ] Tests: every operation of a fixture document renders once.
- [ ] Commit `feat: add the API reference page` with `Closes #<part 7>`.

## Part 8 — Pages still to draw

Drawn on `SMC8Ficd94` with the same style and invented data, each frame
screenshotted and fixed before asking for approval. Token prefix in every
drawing: `pny_`.

- **D1** (first, right after approval of this plan): Login (with first-user
  and registration variants), Ricorrenze (series list, upcoming, "da
  confermare" with confirm/skip, past dates postable by hand), Esercenti
  (list with counts, rename, merge), Pagina del conto (balance chart,
  transactions, valuations for investments, archive).
- **D2**: Profilo, Importa ed esporta, panel for expense/income, dialogs
  (nuovo conto, aggiorna valore, nuovo token shown once, nuovo utente),
  Resoconti tabs Per categoria, Andamento mensile, Patrimonio.
- **D3**: phone layout (navigation, Panoramica, Movimenti with the panel as
  a full-screen sheet, Resoconti) and dark theme (Panoramica, Movimenti with
  panel, Resoconti Sankey, Investimenti); the rest follows the same tokens.

Tasks after approval, one commit each (`feat:`), each with its tests and the
browser check:
- [ ] Task 27: Ricorrenze page.
- [ ] Task 28: Esercenti page.
- [ ] Task 29: Account page.
- [ ] Task 30: Profilo and Importa ed esporta.
- [ ] Task 31: Resoconti tabs Per categoria, Andamento mensile, Patrimonio;
  the expense/income panel and the dialogs as drawn.
- [ ] Task 32: Phone layout, checked at 390 px on every page.
- [ ] Task 33: Dark theme, checked on every page; `Closes #<part 8>`.

## Part 9 — Image and CI

Written together with the maintainer once Parts 1–8 and 10 are ready,
before the first deployment (maintainer, 2026-11-30). The task below is the
starting point for that session.

### Task 34: Dockerfile, verify, release

**Files:** Create `Dockerfile`, `.dockerignore`,
`.github/scripts/next-version.sh`, `next-version.test.sh`,
`smoke-test.sh`, `.github/workflows/verify.yml`, `release.yml` (adapted
from an earlier project)

- Dockerfile: `node:26-alpine` → `golang:1.27-alpine` (`CGO_ENABLED=0`,
  `-X main.version`) → `gcr.io/distroless/static:nonroot`, all by digest;
  `PENNY_DB_PATH=/data/penny.db`, `PENNY_STATIC_DIR=/app/static`, user
  65532, `VOLUME /data`.
- verify.yml: backend (gofmt, `go mod tidy -diff`, vet, `go test -race`),
  frontend (`npm ci`, `gen:api` then `git diff --exit-code src/api`,
  typecheck, test, build), scripts, image build + smoke test on amd64 and
  arm64.
- release.yml: verify → version → build per platform on native runners
  (push by digest) → merge into one manifest `<version>` + `latest` → tag
  without `v` → GitHub Release. Actions pinned by SHA with the version in a
  comment.
- smoke test: starts the image with a `/tmp` volume, checks `/healthz`,
  `/` serves `index.html`, `/api/v1/openapi.json`, `GET /api/v1/me` → 401
  problem+json with `no-store`, stops it.
- [ ] `sh .github/scripts/next-version.test.sh` passes; local image build
  and smoke test pass; container stopped and removed.
- [ ] Commit `ci: build one image for amd64 and arm64 and release on push`
  with `Closes #<part 9>`.

## Part 10 — Converter from Sure

**Dropped by the maintainer (2026-11-30):** the move from Sure is done live
at the migration, through the public API. The converter written for this
part was removed; the task below stays as the record of what was planned.

### Task 35: `penny-from-sure`

**Files:** Create `backend/internal/sure/` (reader, mapping, tests),
`backend/cmd/penny-from-sure/main.go`, `backend/internal/sure/testdata/`
(an invented Sure export), README section

- First step: read Sure's **public source** to pin its export format
  (files, columns, how transfers, valuations, opening balances and
  recurring are represented). Never the maintainer's file, never their
  instance. Mapping questions that are product choices (e.g. Sure account
  types without a Penny subtype, Sure's predicted recurring) go to the
  maintainer as short questions before the code.
- CLI: `penny-from-sure -in export.zip -out penny-export.json`; no network;
  prints counts only (no names, no amounts); refuses to write inside the
  repository's working tree.
- [ ] Tests: the invented export converts to a document that
  `exportdoc.Validate` accepts and `POST /import` loads; a transfer pair
  becomes one transfer; an opening valuation becomes the opening balance;
  investment valuations become valuations; unknown categories → none and
  `needs_review`.
- [ ] Commit `feat: add a converter from a Sure export` with
  `Closes #<part 10>`.
