# Penny

Personal finances, kept by hand, on your own server. Several people can
share one installation, each with completely separate data. Everything the
web app does goes through a documented HTTP API, so a script with a token
can do it too.

![The Panoramica page on a computer, with invented data](docs/images/panoramica.png)

<p>
  <img src="docs/images/resoconti.png" width="49%" alt="The cash flow report on a computer, with invented data">
  <img src="docs/images/investimenti.png" width="49%" alt="Investimenti on a computer, with invented data">
</p>
<p>
  <img src="docs/images/telefono-panoramica.png" width="24%" alt="The Panoramica on a phone, dark theme, with invented data">
  <img src="docs/images/telefono-movimenti.png" width="24%" alt="Movimenti on a phone, with invented data">
  <img src="docs/images/telefono-resoconti.png" width="24%" alt="Resoconti on a phone, with invented data">
  <img src="docs/images/telefono-investimenti.png" width="24%" alt="Investimenti on a phone, with invented data">
</p>

## What it does

- **Accounts**: current accounts, cards, cash and savings, plus investments
  whose value you enter from time to time.
- **Movements**: income and expenses with category, merchant and note;
  transfers between accounts as one operation, with an optional fee;
  refunds lower the expense they refund.
- **Analysis**: look at a period by day, merchant, weekday and size, or
  compare it with another period and the 6-month average.
- **Recurring payments** that post themselves on their due date, or on
  the Friday before or the Monday after when it falls on a weekend.
- **Budgets** per category or per event, with carry-over.
- **Savings goals** that follow the balance of accounts, or pots inside
  an account filled by hand.
- **Reports**: income and expenses by category, a cash flow diagram, net
  worth over time, investment return per year, a whole year at a glance
  against the year before, and the last years side by side.
- **On the phone**: installable as an app, with push notifications that
  never show an amount.
- **Your way**: Italian, English, French, Spanish or German; light or dark
  theme; five accent colours.

**No real financial data ever enters this repository** (see `CLAUDE.md`,
rule zero): every example and screenshot uses invented data.

## Run it

Penny is one container and one SQLite file.

```sh
docker run -d --name penny \
  -p 8080:8080 \
  -v penny-data:/data \
  -e PENNY_TIMEZONE=Europe/Rome \
  ghcr.io/m4rc02u1f4a4/penny:latest
```

Put it behind a reverse proxy with HTTPS, open it, and create the first
account: it becomes the administrator and self-registration closes. Do this
before exposing the instance. The administrator manages accounts (create,
disable, delete, open registration) but can never see anyone's data.

## Configuration

Environment variables only; `.env.example` lists them with comments.

| Variable | Default | Meaning |
|---|---|---|
| `PENNY_LISTEN` | `:8080` | Listen address |
| `PENNY_DB_PATH` | `penny.db` | SQLite database file |
| `PENNY_TIMEZONE` | `Europe/Rome` | Zone of "today" |
| `PENNY_RECURRING_TIME` | `06:00` | Daily run of the recurring payments |
| `PENNY_SECURE_COOKIES` | `true` | Secure flag on the session cookie |
| `PENNY_CLIENT_IP_HEADER` | empty | Client address header behind a proxy |
| `PENNY_SESSION_TTL` | `168h` | Lifetime of a session |
| `PENNY_STATIC_DIR` | empty | Built frontend; empty serves the API only |
| `PENNY_LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error` |

## Good to know

- **Data.** Everything is in `/data/penny.db`: mount a volume there. The
  image runs as user 65532 with a read-only root; only `/data` is written.
- **Backups.** Copy the volume while the container is stopped, or let each
  user download their own data (Impostazioni › Importa ed esporta,
  `GET /api/v1/export`), which `POST /api/v1/import` loads into an empty
  user anywhere. The image has no shell or `sqlite3` for live copies.
- **Upgrades.** Stop the old container, start the new one on the same
  volume. Migrations run at startup, forward only; before applying them
  Penny keeps a copy of the database next to it
  (`penny-pre-<version>.db`, the 3 most recent), so leave room for one
  more database. To go back, put the copy in place of `penny.db` and run
  the old image: an older image refuses to start on a database a newer
  one migrated.
- **HTTPS.** The session cookie is `__Host-penny_session`, `Secure`, so
  the browser sends it over HTTPS only and refuses one set by another host
  of the same domain; `PENNY_SECURE_COOKIES=false` (cookie
  `penny_session`) is for a plain-http test on localhost. Web app and API
  share one origin: no CORS, and browser writes must come from that host.
- **Behind a proxy.** Set `PENNY_CLIENT_IP_HEADER` (for example
  `X-Forwarded-For`) so login limits see real client addresses. Penny trusts
  one hop: it reads the **last** address of the header, the one the proxy
  in front of it wrote. With a chain of proxies, have the closest one put
  the real client last. Set it only when Penny is reachable through the
  proxy alone, or a client could write the header itself.
- **Memory.** A password check takes 64 MiB and they run one at a time:
  a burst of 30 parallel sign-ins peaks at 152 MiB of resident memory at
  most. Give the container no less than 256 MiB.
- **One replica.** The server posts recurring payments itself, at startup
  and daily at `PENNY_RECURRING_TIME`; a restart catches up missed days
  (up to 400 back). Run a single replica.
- **Probes.** `GET /healthz` answers `{"status":"ok","version":…}` while the
  process runs; `GET /readyz` also checks the database (503 when it does
  not answer). Neither reads user data.
  The image's `HEALTHCHECK` runs `/penny healthcheck`, which asks `/healthz`.
- **Privacy.** Logs are JSON lines with method, route, status, duration and
  user id: never amounts, descriptions, merchants or bodies. The app loads
  nothing from outside the installation. The only outbound traffic is push
  notifications, sent by the server to the browsers' push services (Google,
  Mozilla, Apple, Microsoft) over HTTPS, with no amount in them.

## Development

- `backend/`: Go, JSON API under `/api/v1`, SQLite. The API is described in
  `backend/internal/api/openapi.yaml`; a running server serves it at
  `GET /api/v1/openapi.json`.
- `frontend/`: React, TypeScript and Vite, using only the public API.
- The design: `docs/superpowers/specs/2026-11-30-penny-design.md`.

```sh
cd backend && go test ./...
PENNY_SECURE_COOKIES=false PENNY_DB_PATH=/tmp/penny-dev.db go run ./cmd/penny

cd frontend && npm ci && npm test && npm run dev
```

## Releases

Every push to `main` is a release (`.github/workflows/release.yml`). The
version follows the commit types since the last tag (`feat:` minor,
`type!:` or `BREAKING CHANGE:` major, anything else patch). Tests and a
Gitleaks scan run first; then one image is built for linux/amd64 and
linux/arm64, smoke-tested, checked with govulncheck, and published as
`ghcr.io/m4rc02u1f4a4/penny:<version>` and `:latest` with a git tag and a
GitHub Release. A published version never moves to another image.

Pull requests run the same checks (`verify-*.yml`) and a check of the
title; the backend and frontend checks also run weekly for new advisories.
