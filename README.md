# Penny

A self-hosted personal finance tracker for people who keep their accounts by
hand. Several users per installation, each fully separate. The HTTP API is
the product: anything the web interface does, a script with a token can do.

![Penny's Panoramica page, with invented data](docs/images/panoramica.png)

- Accounts: cash-like (current account, credit card, cash, savings) and
  investments valued from time to time; money paid into an investment from
  outside (a pension fund's contributions) counts as capital, not gain.
- Transactions with categories (two levels, refunds netted), merchants and
  notes; transfers as one operation with an optional fee.
- Recurring series that post themselves on their due date.
- Reports: income and expenses by category, a cash flow Sankey diagram, net
  worth over time, investment return per year (Modified Dietz).
- Movement analysis: a period's expenses or income by day, merchant,
  weekday and size, and compared with another period and the 6-month
  average, with the same filters as the list.
- The interface in Italian, English, French, Spanish or German, chosen by
  each user and saved on the account (the browser's language until then);
  dates and amounts follow it.
- Light and dark themes and an accent colour (violet, blue, teal, pink or
  graphite), each a choice of the browser.
- Push notifications on the phone or computer, never with an amount: a
  recurring payment waiting to be confirmed, a budget over its amount or
  above its pace. The server sends them itself (Web Push, its VAPID key
  made on first start and kept in the database), so it needs outbound
  HTTPS to the browsers' push services (Google, Mozilla, Apple,
  Microsoft).
- Installable on a phone (PWA): no zoom, new releases applied by themselves
  when nothing is open, amounts blurred while the app is in the background.
  The service worker keeps only the app itself, never the API's answers:
  without a connection the app opens and says so.

The design is in `docs/superpowers/specs/2026-11-30-penny-design.md`.

**No real financial data ever enters this repository** (see `CLAUDE.md`,
rule zero).

## Layout

- `backend/`: Go, JSON API under `/api/v1`, SQLite. The API is described
  by `backend/internal/api/openapi.yaml`, which a running server serves as
  `GET /api/v1/openapi.json` (no credentials needed).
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
| `PENNY_CLIENT_IP_HEADER` | empty | Client address header behind a proxy (see Behind a proxy) |
| `PENNY_SESSION_TTL` | `168h` | Fixed lifetime of a session |
| `PENNY_STATIC_DIR` | empty | Built frontend; empty serves the API only |
| `PENNY_LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error` |

## Development

```sh
cd backend
go test ./...
PENNY_SECURE_COOKIES=false PENNY_DB_PATH=/tmp/penny-dev.db go run ./cmd/penny
```

## Deployment

Penny is one container and one SQLite file.

```sh
docker run -d --name penny \
  -p 8080:8080 \
  -v penny-data:/data \
  -e PENNY_TIMEZONE=Europe/Rome \
  ghcr.io/m4rc02u1f4a4/penny:latest
```

- **Data.** Everything lives in `/data/penny.db` (plus its `-wal` and `-shm`
  files while it runs): mount a volume there. The image runs as user
  65532 with a read-only root filesystem; only `/data` is written.
- **HTTPS.** Put Penny behind a reverse proxy that terminates TLS. The
  session cookie is `Secure` by default, so the browser sends it over HTTPS
  only; set `PENNY_SECURE_COOKIES=false` only for a plain-http test on
  localhost. With secure cookies on, every response also carries
  `Strict-Transport-Security: max-age=31536000`.
- **Behind a proxy.** Set `PENNY_CLIENT_IP_HEADER` (for example
  `X-Forwarded-For`) so the login limits count real client addresses
  rather than the proxy's: without it every client behind the proxy shares
  one address, and Penny logs a warning (once) when a request comes from a
  private or loopback address with the variable unset. Penny trusts one
  hop: it takes the **last** element of the header's last value, the one
  written by the proxy right in front of it. That is the client when that
  proxy appends the address it sees (nginx `$proxy_add_x_forwarded_for`,
  Traefik, Caddy) or overwrites the header. With more proxies in a chain,
  make the one closest to Penny put the real client last: have it
  overwrite a header with the address the outer proxy vouches for (for
  example nginx `real_ip_header` + `set_real_ip_from`, then
  `X-Real-IP $remote_addr`) and name that header here. Set the variable
  only when Penny cannot be reached except through the proxy: otherwise a
  client can write the header itself.
- **Same origin.** The web app and the API are served by the same process
  on the same host: no CORS. Writes from a browser must come from that host
  (the API checks `Origin`).
- **First start.** The first account created through the login page
  becomes the administrator, then self-registration is closed. Create it
  before exposing the instance. The administrator manages accounts
  (create, disable, give one-time codes to reset passwords, open
  registration) and cannot see anyone's data or learn their password.
- **Probes.** `GET /healthz` is the liveness probe: it answers
  `200 {"status":"ok","version":…}` as long as the process runs, and
  touches nothing. `GET /readyz` is the readiness probe: it runs
  `SELECT 1` on the database and answers `200 {"status":"ok"}`, or
  `503 {"status":"unavailable"}` when the database does not answer.
  Neither reads any user's data.
- **Recurring series** are posted by the server itself: once at startup and
  every day at `PENNY_RECURRING_TIME` in `PENNY_TIMEZONE`. Several replicas
  would each run them: run one replica (SQLite has one writer anyway). A
  restart catches up missed due dates (up to 400 days back).
- **Upgrades.** Migrations run at startup, forward only; stop the old
  container before starting the new one on the same volume. Before
  applying new migrations to an existing database, Penny writes a copy of
  it next to it, `penny-pre-<schema version>.db` (for example
  `/data/penny-pre-0002.db`), and keeps the 3 most recent copies: to go
  back, stop Penny and put the copy in place of `penny.db` with the old
  image. Leave room on the volume for one more database.
- **Backups.** Either copy the volume while the container is stopped, or let
  each user download their own data with `GET /api/v1/export` (Impostazioni
  › Importa ed esporta), which `POST /api/v1/import` loads back into an empty
  user on any installation. The image has no shell or `sqlite3`: a live copy
  of the database file is not safe without them.
- **Logs** are JSON lines on stderr: method, route template, status,
  duration, user id. Never amounts, descriptions, merchants, query strings
  or bodies.
- **No outbound traffic.** The server and the web app call nothing outside
  the installation: fonts and icons are in the image.

## Image and releases

One image, `ghcr.io/m4rc02u1f4a4/penny`, for linux/amd64 and linux/arm64:
the Go binary serves the built frontend. It runs as user 65532 with a
read-only root; the database lives in `/data` (a volume), and it listens on
`:8080`. `/healthz` answers `{"status":"ok","version":…}` (liveness) and
`/readyz` checks the database (readiness).

Every push to `main` is a release (`.github/workflows/release.yml`): the
version comes from the commit types since the last tag (`feat:` minor,
`type!:` or a `BREAKING CHANGE:` footer major, anything else patch), the
tests of what changed and the Gitleaks scan run first, the image is built
reproducibly for both platforms, run once the way production runs it
(`.github/scripts/smoke-test.sh`), its binary checked with govulncheck, then
tagged `<version>` and `latest`, and the git tag (no `v`) and the GitHub
Release follow. When nothing that ends up in the image changed, the previous
image is retagged. A published version is never moved to another image.
Push to `main` only when a release is wanted.

Pull requests run `verify-backend.yml` (gofmt, tidy, vet, race tests,
govulncheck), `verify-frontend.yml` (API types up to date, typecheck, tests,
build, npm audit), `verify-image.yml` (both platforms build, smoke test),
`verify-secrets.yml` (Gitleaks, with the IBAN and card number tripwires of
`.gitleaks.toml`) and a check of the title. The backend and frontend checks
also run weekly, for new advisories, and so does `check-tool-versions.yml`,
which warns when govulncheck or Gitleaks, pinned by hand, has a newer
release.
