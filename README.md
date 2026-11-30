# Penny

A self-hosted personal finance tracker for people who keep their accounts by
hand. Several users per installation, each fully separate. The HTTP API is
the product: anything the web interface does, a script with a token can do.

- Accounts: cash-like (current account, credit card, cash, savings) and
  investments valued from time to time.
- Transactions with categories (two levels, refunds netted), merchants and
  notes; transfers as one operation with an optional fee.
- Recurring series that post themselves on their due date.
- Reports: income and expenses by category, a cash flow Sankey diagram, net
  worth over time, investment return per year (Modified Dietz).

The design is in `docs/superpowers/specs/2026-11-30-penny-design.md`.

**No real financial data ever enters this repository** (see `CLAUDE.md`,
rule zero).

## Layout

- `backend/`: Go, JSON API under `/api/v1`, SQLite.
- `frontend/`: React + TypeScript + Vite; it uses only the public API.

## Configuration

Environment variables only; `.env.example` lists them with comments.

| Variable | Default | Meaning |
|---|---|---|
| `PENNY_LISTEN` | `:8080` | Listen address |
| `PENNY_DB_PATH` | `penny.db` | SQLite database file |
| `PENNY_TIMEZONE` | `Europe/Rome` | Zone of "today" |
| `PENNY_RECURRING_TIME` | `06:00` | Daily run of the recurring series |
| `PENNY_SECURE_COOKIES` | `true` | Secure flag on the session cookie |
| `PENNY_CLIENT_IP_HEADER` | empty | Client address header behind a proxy |
| `PENNY_SESSION_TTL` | `168h` | Fixed lifetime of a session |
| `PENNY_STATIC_DIR` | empty | Built frontend; empty serves the API only |
| `PENNY_LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error` |

## Development

```sh
cd backend
go test ./...
PENNY_SECURE_COOKIES=false PENNY_DB_PATH=/tmp/penny-dev.db go run ./cmd/penny
```

## Image and releases

One image, `ghcr.io/m4rc02u1f4a4/penny`, for linux/amd64 and linux/arm64:
the Go binary serves the built frontend. It runs as user 65532 with a
read-only root; the database lives in `/data` (a volume), and it listens on
`:8080`. `/healthz` answers `{"status":"ok","version":…}`.

Every push to `main` is a release (`.github/workflows/release.yml`): the
version comes from the commit types since the last tag (`feat:` minor,
`type!:` major, anything else patch), the tests of what changed run first,
the image is built for both platforms, run once the way production runs it
(`.github/scripts/smoke-test.sh`), then tagged `<version>` and `latest`, and
the git tag (no `v`) and the GitHub Release follow. When nothing that ends
up in the image changed, the previous image is retagged. Push to `main` only
when a release is wanted.

Pull requests run `verify-backend.yml` (gofmt, tidy, vet, race tests,
govulncheck), `verify-frontend.yml` (API types up to date, typecheck, tests,
build, npm audit), `verify-image.yml` (both platforms build, smoke test),
`verify-secrets.yml` (Gitleaks) and a check of the title. The backend and
frontend checks also run weekly, for new advisories.

## Moving from Sure

`penny-from-sure` turns a Sure export (the ZIP of "Export data", or its
`all.ndjson`) into a Penny export document, to load into an empty user with
`POST /api/v1/import`. It works offline, prints only counts, and refuses to
write inside a git repository: keep the export and the result outside this
working tree, and never commit them.

```sh
cd backend
go run ./cmd/penny-from-sure -in ~/private/sure-export.zip -out ~/private/penny-export.json
```

What it keeps: accounts (loans and other liabilities are left out), two
levels of categories, merchants, transactions (the sign flipped: in Sure a
positive amount leaves the account; split transactions become one
transaction per part), transfers whose two sides match, opening balances
and the valuations of investment accounts. What it leaves out, and says so:
Sure's predicted recurring transactions, tags, trades and holdings,
reconciliations of cash accounts, transactions marked as excluded, rows in
currencies other than the euro (`-skip-foreign`; without it the conversion
stops).
