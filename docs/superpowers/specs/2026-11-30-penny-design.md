# Penny — design

Status: **approved by the maintainer** (2026-11-30). Items under
"Author's calls" stand until the maintainer says otherwise.

Every example in this document is invented (rule zero, `CLAUDE.md`).

## Intent

A person who keeps their finances by hand wants to know, without fighting
the tool: where the money went this month and this year, how much was put
aside, and how much each investment really earned once their own deposits
are taken out.

Existing self-hosted tools are built around bank connections. Used by hand
they get in the way: a transfer is two separate entries to edit one by one,
recurring payments are only *predicted* and never written, reports count a
refund as income instead of netting it against the expense, an investment
kept as a series of balances has no return at all, and data such as
categories hides inside the settings.

Penny is the same idea without those frictions. The HTTP API is the
product: anything the web interface does, a script with a token can do,
so what a bank connection would do is a small script outside Penny.

## Goals

- Recording an expense, an income or a transfer takes one form, and a
  transfer is one thing from creation to deletion.
- Recurring payments post themselves on their due date.
- Every report shows categories **net of refunds**.
- A cash flow **Sankey diagram** for any month or year (required by the
  maintainer).
- The return of each investment account per year, net of deposits and
  withdrawals.
- A complete, documented API with long-lived tokens, good enough to build
  importers and integrations on without reading the source.
- Several users per installation, each fully separate from the others.

## Non-goals

- Bank connections, market prices, AI, any outside data source inside the
  server.
- Currencies other than the euro.
- Budgets (not in this design: see `2026-12-01-budget-design.md`).
- Anything shared between users: shared accounts, households, joint reports.
- Securities, holdings, lots: an investment account is a value over time.
- A native mobile app.
- Double-entry bookkeeping exposed to the user.

## Anti-goals

- Real financial data in the repository, in any form (rule zero).
- The server talking to any third party: no telemetry, no CDN, no remote
  fonts or icons at runtime, no update checks. It must work fully offline.
- Amounts, descriptions, merchants or search terms in the server logs.
- Editing a transfer leg by leg, or a transfer whose legs can disagree.
- Data that lives in the settings: categories, merchants and recurring
  series are pages of their own.

## Approaches

Two ways to build it were considered:

- **A — JSON API plus a separate single-page frontend.** A Go server that
  exposes only a JSON API (with an OpenAPI description), and a React +
  TypeScript + Vite frontend that uses only that API, shipped in one image.
  The API is complete by construction, because the interface has no other
  way in. Two parts to build in one repository.
- **B — server-rendered pages with a JSON API next to them.** Less
  JavaScript, but two front doors to keep in step (every function written
  twice), and the Sankey, side panels and filters need substantial
  JavaScript anyway.

**Chosen: A** (maintainer, in the style of another of their projects). B
works against the point of the product, an API good enough to be the only
way in.

## Decided by the maintainer

- Name **Penny**; personal project, public repository.
- API first: no built-in integrations, "a well-made API is enough".
- Multi-user from the start; **each user has their own resources and
  nothing is shared**.
- Approach A, Go backend + React frontend, SQLite. (PostgreSQL is not a
  target now: queries just avoid SQLite-only SQL, with no Postgres driver
  or CI matrix; author's call 15.)
- The look first followed Sure's visual language (light grey surface,
  white cards with a hairline shadow, Geist, coloured category pills),
  with **one sidebar holding every section**, and categories out of the
  settings. Mockups: Doop canvas `SMC8Ficd94`, frames 1–6 (overview,
  transactions with the transfer panel, investments, categories, reports
  with the Sankey, settings). Since issue #171 it is the «D3» style of the
  canvas page «Nuovo stile», palette A: a lilac-grey surface, white cards
  with large rounded corners and no shadow, a dark rounded sidebar, the
  net worth on a dark block, lilac and violet accents, titles and big
  figures in Bricolage Grotesque, text in Inter, both self-hosted.
- The cash flow Sankey must be there.
- Functional scope (accepted as proposed): manual cash and investment
  accounts; transfers as one operation with an optional fee; two-level
  categories with refunds netted; recurring series that post themselves;
  return per account per year; euro only; no budgets for now (added later by
  `2026-12-01-budget-design.md`).
- Refund convention: a refund goes in the category of the expense it
  refunds (a phone bill refunded by an employer goes in the phone's
  category).
- Investment returns: what happens inside an investment account
  (dividends, its own fees, taxes) is part of its return and never income
  or expense; only transfers, and capital flows from outside Penny
  (issue #106), count as money paid in or taken out. The fee
  of a transfer to or from an investment is paid and recorded on the cash
  account, is not subtracted from the return, and is shown in a dedicated
  "Spese di gestione" box on the investment page.

## Domain model

All money is **integer cents** (`int64`) in the database, the API and the
frontend. A transaction's amount is signed: negative is money leaving the
account, positive is money entering it. Dates are calendar dates
(`YYYY-MM-DD`) with no time and no time zone; "today" is computed in the
installation's time zone (`PENNY_TIMEZONE`).

Every row below except `user` belongs to exactly one user (`user_id`), and
every reference between rows must stay inside the same user: a transaction
can only point at its owner's account, category and merchant.

### Users and access

- **User**: username (unique), email, password hash, role `admin` or
  `user`, disabled flag. Users sign in with username and password.
- **Session**: an HttpOnly cookie for the web interface.
- **API token**: belongs to one user, has a name and a scope (`read` or
  `read-write`), is shown once at creation and stored hashed, prefix
  `pny_`, no expiry, revocable. A `read` token is refused every non-safe
  method. A token reaches the user's data, never the account itself:
  changing password or email, managing tokens and deleting the account
  need a browser session.
- **Administrator**: manages users (create, disable, delete, open or close
  self-registration). The administrator has **no way to read another
  user's data**: no endpoint returns it, every data query is filtered by
  the caller's own `user_id` taken from the session or token, never from
  the request, and after creating a user the administrator never sets or
  learns their password. There is no password reset (the one-time codes
  of issue #101 went with issue #207): a user who has lost the password is
  deleted by the administrator and signs up again.

### Accounts

- **Account**: name, kind `cash` or `investment`, subtype (cash:
  `current`, `credit_card`, `cash`, `savings`; investment: `brokerage`,
  `pension`, `deposit`, `other`), colour and icon, **opening date and
  opening balance** (0 by default), archived flag, sort order.
- The opening balance is what the account held on its opening date, before
  anything Penny records. It is never a transaction, so it never shows as
  income. For an investment account it counts as **money paid in** on the
  opening date: an existing portfolio entered with its current value starts
  with no gain, not with all of it.
- A **cash account**'s balance on a date is its opening balance plus the
  sum of its transactions up to that date.
- An **investment account**'s value on a date is its latest **valuation**
  on or before that date, plus the net flows (transactions and transfer
  legs) dated after that valuation up to the date. So a deposit raises the
  value immediately, and the next valuation sets it to what it really is.
  Before its first valuation the value is the opening balance plus the sum
  of its flows.
- **Archiving** hides an account from the sidebar and from the forms. It
  never changes history: every report includes archived accounts for the
  dates they hold money, so net worth, returns and transfers to a closed
  account stay as they were.
- **Valuation**: investment accounts only; date and value; at most one per
  account per date.
- An account with transactions can be archived, not deleted. Deleting an
  empty account is allowed.

### Transactions

- **Transaction**: account, date, signed amount, description, optional
  category, optional merchant, optional note, `needs_review` flag,
  optional `external_id`, `capital_flow` flag, optional
  `fee_cost_account_id`, optional cashback.
- **Cashback** (issue #110, maintainer's choices): an expense of a cash
  account can carry a cashback, a percentage (`cashback_bp`, basis points)
  and the account it goes to (`cashback_account_id`, any account, the same
  one included). The server keeps one linked transaction for it, like the
  legs of a transfer: |expense| × percentage rounded down to the cent, as
  banks credit it (issue #116; none when it rounds to 0), the expense's date, category Cashback,
  description "Cashback", on that account, a capital flow when the
  account is an investment (so it is income and money paid in, never
  gain). It follows its expense (amount, date, percentage, account), goes
  when the expense goes or loses its cashback, and is read-only on its
  own (`cashback_read_only`). The panel shows a "Cashback" switch on an
  expense of a cash account, with percentage, account and the computed
  amount; it proposes the percentage and account of the last expense
  with cashback of the same paying account (list filter `cashback=true`).
  The lists nest the cashback under its expense when both are there, and
  clicking it opens the expense. The export keeps the two fields on the
  expense and leaves the linked transaction out; import makes it again.
- **The category field** of the movement and series panels is searched by
  typing (issue #111): the menu filters categories by name, ignoring case
  and accents; a parent that matches brings its subcategories, a
  subcategory that matches shows its parent beside it. Arrows and Enter
  pick, Escape closes; with nothing typed it lists everything, parents
  before their subcategories.
- `fee_cost_account_id` (issue #107) names the investment whose
  management cost a transaction of a cash account is: a deposit's yearly
  fee or a stamp duty charged on the current account without any
  transfer. It needs a cash account and an investment account
  (`fee_cost_on_investment_account`, `fee_cost_not_investment`): an
  investment's own costs recorded on it stay part of its return. The
  server then sets the category to "Spese di gestione" and refuses any
  other; clearing it takes the category off unless a new one comes with
  it. Reports treat it like the fee of a transfer with that investment:
  not an expense, part of investment fees and of that account's yearly
  fees. An account named by one cannot be deleted or change kind
  (`account_in_use`, `account_kind_locked`).
- `capital_flow` (issue #106, false by default) marks money paid into an
  investment account (positive) or taken out of it (negative) from outside
  Penny, without any cash account of the user: the employer's contribution,
  the severance pay (TFR) or the member's own contribution withheld from
  the payslip that reach a pension fund, a redemption paid out elsewhere.
  It is allowed only on a transaction of an investment account that is not
  a transfer leg (`capital_flow_on_cash_account` otherwise). It counts as
  money paid in or taken out, like a transfer leg, for every return, and
  as income or expense in its category, like a transaction on a cash
  account; the account's value is the same either way. A PATCH turns a
  movement already recorded into a capital flow, or back. The interface
  shows it as a switch in the movement panel ("Versamento esterno" or
  "Riscatto esterno") and as a tag on the row. Recurring series do not
  carry it: contributions are recorded by hand (maintainer's choice).
- `needs_review` marks what a person should look at (shown as "da
  rivedere"). The API sets it on a transaction created without a category,
  a client may set it explicitly, and saving the transaction from the
  interface clears it.
- `external_id` is the importer's key: unique per user, so posting the same
  imported line twice is a 409, not a duplicate. It never locks any field
  (unlike Sure, where it made an entry read-only).

### Transfers

- **Transfer**: from account, to account (different, same user), date,
  amount (> 0), optional fee (≥ 0) with the account that paid it (default:
  the from account) and its category, optional note, optional
  `external_id`.
- Stored as one `transfer` row plus its legs, which are transactions
  carrying `transfer_id`: the outgoing leg, the incoming leg and, when
  there is a fee, a fee leg. Legs are **read-only** through the transaction
  endpoints (409 on update or delete); the transfer is created, edited and
  deleted as a whole, in one database transaction.
- Legs have no category and never count as income or expense.
- **Whose cost the fee is** follows from the two accounts' kinds, so the
  user never picks it in the usual cases:
  - between a cash account and an investment account, in either direction,
    the fee is a **management cost of that investment** ("spese di
    gestione"). It is paid and recorded on the account that pays it, the
    cash account by default. It is **never subtracted from the
    investment's return** and never counted as money invested: the
    investment page shows it in a "Spese di gestione" box of its own, for
    the year and in total. It is not an expense either: reports put it
    with the money that went into investments (issue #15);
  - between two cash accounts it is an ordinary **expense**, in the
    category the transfer names, or uncategorised (the system category
    "Commissioni" was dropped by the maintainer, issue #15);
  - between two investment accounts it is a management cost of the
    **receiving** account by default; only in this case the transfer panel
    shows a "Commissione a carico di" field to move it to the other one.

  The account that *pays* the fee (whose balance goes down) is a separate
  field, the from account by default; it does not change whose cost it is.

### Categories and merchants

- **Category**: name, colour, icon, optional parent, sort order. At most
  two levels: a category with a parent cannot have children. A
  subcategory shows its parent's colour. Names are unique per user.
- Deleting a category requires saying where its transactions go (another
  category or none); its subcategories go with the same choice.
- **System categories** (maintainer's request): every user has them from
  the start, they are listed with the others and marked with an
  "automatica" badge. Their name and place are fixed: they cannot be
  renamed, deleted, moved to another parent or given subcategories of
  one's own; colour, icon and order can change. They carry a stable key (`system_key`), so the server finds
  them by key, never by name. Three of them; the first two are assigned by
  the server only and never picked by hand, so they always mean exactly
  that:
  - **Investimenti** (`investments`): the top category of the money that
    goes into investments. It takes no subcategory but the next one.
  - **Spese di gestione** (`investment_fees`), under Investimenti: the
    fees of transfers to and from investments, and the transactions of
    cash accounts that name an investment as their cost account (issue
    #107). The movement panel offers it on a cash account, where choosing
    it asks "Di quale investimento"; the API takes the cost account, not
    the category.
  - **Cashback** (`cashback`), top level, issue #110: the category of the
    cashback kept for an expense. Unlike the two above it can also be
    picked by hand, for a lump-sum cashback not tied to one expense. An
    installation older than it keeps the ordinary top-level category the
    user named "Cashback" (case aside), which becomes the system one with
    its movements; an export from before it imports the same way.

  "Commissioni" (`fees`) was a third one until issue #15. An existing
  installation loses it when it upgrades: deleted if unused, otherwise
  kept as an ordinary category with what it holds. An export that still
  has it imports it as an ordinary category.
- **Merchant**: name, unique per user. Created on the fly when a
  transaction names one that does not exist. Merging two merchants moves
  the transactions. Deleting one (issue #275) leaves its transactions,
  splits and series without a merchant; those with no description take the
  merchant's name as theirs, or nothing would tell what they are.

### Recurring series

- **Series**: either a transaction template (account, amount, description,
  category, merchant) or a transfer template (from, to, amount, fee);
  a schedule (every N days, weeks, months or years from an anchor date;
  monthly series keep the anchor's day, clamped to the month's last day);
  start date, optional end date; active or paused; `auto_post` on or off.
- **Weekend shift** (issue #231): a due date on a Saturday or a Sunday is
  posted on that day (`none`, the default), on the Friday before or on the
  Monday after; holidays are not considered. The occurrence keeps the
  nominal date as its identity, and start and end bound nominal dates, so
  a series ending on a Saturday still posts its last due date on the
  Monday. Changing the shift is not a reschedule: what was handled stays
  handled. Daily series have no shift.
- Each due date is an **occurrence** with a state: `pending`, `posted`
  (linked to the transaction or transfer it created) or `skipped`. The
  pair (series, due date) is unique, so a date can never be posted twice.
- The server checks once a day at `PENNY_RECURRING_TIME`, and at startup.
  For each active series it walks the due dates from the later of the start
  date and the last handled occurrence up to today:
  - `auto_post` on: the occurrence is posted with the template.
  - `auto_post` off: it stays `pending` ("da confermare") until the user
    confirms it, possibly changing amount or date, or skips it.
- Due dates before the series was created are never posted automatically;
  they can be posted by hand from the series page.
- A payment that arrives early (issue #273): the next due date, and only
  that one, can be posted by hand before its day, on the day it arrived. It
  counts as handled and the following ones keep their dates.
- Pausing a series stops new occurrences; editing it changes only future
  ones; deleting it keeps everything it already posted. Resuming it, or
  moving the end of one that was over (issue #243), posts nothing for the
  time in between.
- A series that touches an archived account (its own, a transfer's
  destination or the fee's) is stopped the same way, and carries on from
  the day the account is opened again (issue #244).

## Reports

All reports take a period (a month, a year or a custom range) and work on
all the caller's accounts, archived ones included (see Accounts), unless
filtered.

- **Income and expenses**: non-transfer transactions on **cash accounts**,
  capital flows on investment accounts (`capital_flow`, issue #106), plus
  the fee legs of transfers between two cash accounts, grouped by
  category. A management cost of an investment ("Spese di gestione") is
  **not an expense** (maintainer's choice, issue #15): it stays out of the
  expenses, the expenses by category and the monthly trend, and goes with
  the money invested. Other transactions on investment accounts (dividends,
  the account's own fees, taxes withheld) are never income or expense:
  they are part of that account's return. A category's **net** is the sum of its signed
  amounts; a parent's net includes its children's. A category with a
  negative net is an expense of that size; one with a positive net is
  income. A refund therefore lowers its expense instead of appearing as
  income. Uncategorised transactions form their own group.
- **Invested**: the money moved from cash accounts to investments in the
  period, minus what came back: transfer amounts only, minus the fees the
  investment accounts paid (they are "Spese di gestione"), plus the capital
  flows (paid in from outside, or taken out when negative). It is not an
  expense. A capital flow therefore raises income (or expenses) and
  invested (or lowers it) by the same amount: left over never moves
  (maintainer's choice, issue #106).
- **Investment fees**: the management costs of the period, whichever
  account paid them: fees of transfers with an investment and
  transactions with a cost account (issue #107).
- **Put aside** ("Messo da parte" on Panoramica): income − expenses, with
  the part of it that went into investments (invested + investment fees)
  shown beside it.
- **Left over**: income − expenses − invested − investment fees.
- **Cash flow Sankey** (frame 5). The server first nets every **leaf**: a
  subcategory, a parent's own transactions outside its subcategories
  ("Altro <parent>"), a category without children, and "Senza categoria".
  A leaf with a positive net is income, one with a negative net is an
  expense, zero is left out. Netting per leaf is what keeps every node
  balanced: a subcategory whose refunds exceed its spending becomes a
  small income leaf instead of a negative link. Then four columns:
  1. Income leaves, grouped under their parent category.
  2. One "Entrate" node with the total income.
  3. Expense parents (each the sum of its expense leaves), then
     "Investimenti" (invested + investment fees), then "Rimasto sui conti".
  4. The expense leaves of parents that have more than one; under
     Investimenti, "Versato" and "Spese di gestione" when there are both.

  If left over is negative, it becomes an input node "Preso dai
  risparmi" in column 1, so the diagram still balances; likewise a net
  withdrawal from investments is an input node "Ritirato dagli
  investimenti". The API returns nodes and links with values in cents; the
  frontend only draws them.
- **Net worth over time**: the sum of all account values, sampled per day,
  week or month depending on the range.
- **The headline and its change follow the chart's period** (issue #108,
  maintainer's choices), on Panoramica and on an account's page alike.
  The headline is the value at the end of the window: today, or 31
  December of a past year ("Patrimonio netto al 31 dicembre 2025"). The
  change is that value minus the value on the day before the window
  starts, labelled by that day: "rispetto a fine 2025" for a year,
  "rispetto a 30 giorni fa", "6 mesi fa", "fine novembre 2025" for the
  last 12 months, and in the same way for the last 3 years (issue #271:
  36 whole months, or from the first opening when the history is
  shorter). When the window starts before the first opening (the
  first account's on Panoramica, the account's own on its page), and
  always for "Tutto", there is nothing to compare with and no change is
  shown. An investment account's page keeps, for the current period, the
  note on its last valuation instead of the change.
- **Movements still to come on an investment** (issue #270): the list on
  an investment account's page stops at today. Anything dated later,
  mostly cashbacks that come in on another day, is in one line above it
  with how many, their sum and the last date; it opens on them, starts
  closed, and is not there when nothing is to come. Cash accounts list
  every date.
- **Investment return** (frame 3), per investment account and per
  calendar year, the current year up to today:
  - net paid in = the amounts transferred into the account minus the
    amounts transferred out, **transfers only, fees excluded**, plus its
    capital flows (issue #106). Other transactions on the account itself
    (dividends, its own fees, taxes) are not paid in: they are part of the
    gain (maintainer's choice);
  - management costs ("Spese di gestione": the fees of the transfers to
    and from the account, and the transactions of cash accounts that name
    it as their cost account) are reported per year and in total next to the
    return, **never subtracted from it** (maintainer's choice);
  - gain = value at year end − value at year start − net paid in during
    the year;
  - return % = gain ÷ (value at start + Σ flowᵢ × days remaining after
    flowᵢ ÷ days in the period), the Modified Dietz method, so a deposit
    in December does not weigh like one in January;
  - the first year starts on the account's first flow or valuation, and
    an account's opening counts as money paid in, not as gain;
  - a total row: total gain = current value − total net paid in, with the
    percentage on total net paid in.

  The year a gain lands in follows the valuations: if the last valuation
  of a year is in October, what happened between October and December
  shows in the next year. The response says, for each year, the date of
  the last valuation it used.

## API

- JSON over HTTP under `/api/v1`, described by an OpenAPI document at
  `/api/v1/openapi.json`, with a reference page in the app. A test checks
  that every route is in the document and the other way round.
- Authentication: the session cookie (web interface) or
  `Authorization: Bearer pny_…` (scripts).
- Errors: `application/problem+json` with a stable machine-readable `code`
  per error (e.g. `transfer_leg_read_only`, `category_depth_exceeded`).
- Lists: cursor pagination (`limit`, `cursor`), newest first by default.
- Every `/api` response is `Cache-Control: no-store`.

Resources (the exact shapes are the builder's, following the model above):

| Area | Endpoints |
|---|---|
| Session | `POST /auth/login`, `POST /auth/logout`, `GET /me`, `PATCH /me`, `POST /me/password` |
| Tokens | `GET/POST /tokens`, `DELETE /tokens/{id}` |
| Users (admin) | `GET/POST /users`, `PATCH/DELETE /users/{id}`, `GET/PATCH /settings/registration` |
| Accounts | `GET/POST /accounts`, `GET/PATCH/DELETE /accounts/{id}`, `GET/POST /accounts/{id}/valuations`, `PATCH/DELETE /valuations/{id}` |
| Transactions | `GET/POST /transactions`, `GET/PATCH/DELETE /transactions/{id}`, `POST /transactions/batch` |
| Transfers | `GET/POST /transfers`, `GET/PATCH/DELETE /transfers/{id}` |
| Categories | `GET/POST /categories`, `PATCH /categories/{id}`, `POST /categories/{id}/delete` (with the target) |
| Merchants | `GET/POST /merchants`, `PATCH/DELETE /merchants/{id}`, `POST /merchants/{id}/merge` |
| Recurring | `GET/POST /recurring`, `GET/PATCH/DELETE /recurring/{id}`, `GET /recurring/{id}/occurrences`, `POST /occurrences/{id}/confirm`, `POST /occurrences/{id}/skip` |
| Reports | `GET /reports/summary`, `/reports/categories`, `/reports/cashflow`, `/reports/net-worth`, `/reports/investments` |
| Data | `GET /export`, `POST /import` |

- `GET /transactions` filters: account, category (including its
  subcategories), merchant, date range, `needs_review`, kind (expense,
  income, transfer), free text `q` on description, merchant and note.
- `POST /transactions` and the batch accept a merchant **by name**
  (created if missing) as well as by id, so an importer needs no lookup.
- `POST /transactions/batch` is all or nothing and reports, per line,
  created or duplicate (`external_id`).
- `GET /export` returns everything the user owns as one JSON document
  (versioned format, references by key, not by internal id); `POST
  /import` loads such a document into an **empty** user. It is the backup
  and the way to move a user between installations.

## Interface

Pages, all in the one sidebar (frames 1–6):

- **Panoramica**: net worth with its trend, the month's income and
  expenses net of refunds, amount put aside, expenses by category, next
  occurrences, latest transactions. The current month or year counts up
  to today: a movement with a later date counts from its day (issue #279).
- **Movimenti**: grouped by day with filters; a transfer is one row
  (`Conto corrente → Portafoglio titoli`); editing opens a side panel. The
  sidebar shows how many transactions need review. A switch shows the
  same filtered movements as Lista, Analisi or Confronta
  (`2026-12-02-movement-analysis-design.md`).
- **Ricorrenze**: series and their upcoming and pending occurrences.
- **Resoconti**: tabs Flusso di cassa (Sankey), Per categoria, Andamento
  mensile, Patrimonio; period picker; CSV export of what is shown.
- **Investimenti**: per account value, paid in, total gain, this year's
  gain, a "Spese di gestione" box (this year and in total), the yearly
  return chart and table; "Aggiorna valore" adds a valuation.
- **Conti** (sidebar list): balances grouped by kind; each opens the
  account's page with its transactions and balance chart.
- **Categorie** and **Esercenti**: their own pages. System categories sit
  in the list with an "automatica" badge; their name field is read-only.
- **Impostazioni**: Profilo, Utenti (admin only), Accesso alle API,
  Importa ed esporta, Aspetto. Nothing else.

Interface text is Italian. Light and dark themes, and an accent colour
(violet, blue, teal, pink, graphite; canvas frame 55), both kept by the
browser. It must work on a phone; the phone layout is not drawn yet (see
"Still to design").

## Configuration

Environment variables only, prefix `PENNY_`, each with a safe default
where one exists: listen address, database path, time zone (default
`Europe/Rome`), time of the daily recurring run, secure cookies on or off,
the header carrying the client IP behind a proxy (for rate limits). The
full list is the builder's, kept in one place in the code, in
`.env.example` and in the README.

## Security and privacy

- Passwords hashed with Argon2id; login rate-limited per IP and per user.
- Fixed-lifetime sessions, revoked on logout and on password change; a
  password change can revoke the API tokens too.
- Every data query filtered by the authenticated user; a test suite tries
  every endpoint with a second user's ids and expects 404.
- Logs: method, route template, status, duration, user id. Never amounts,
  descriptions, merchants, query strings or request bodies.
- No outbound network calls from the server or the built frontend.
- Security headers with a strict CSP (no inline scripts, no remote
  origins).

## Build and release

- One image with the Go binary serving the built frontend; base images
  pinned by digest; linux/amd64 and linux/arm64.
- Every push to `main` is a release, as in the maintainer's other projects:
  version from the commit types, image `latest` + version, git tag without
  `v`, GitHub Release. Pushing only on the maintainer's request.
- The deployment lives outside this repository and is not described here.

## Author's calls

To check while reading; each stands until the maintainer says otherwise.

1. **First user becomes administrator**, then self-registration is closed
   by default; the administrator creates the others or opens it.
2. **The administrator cannot read anyone's data**, not even through the
   API: they manage accounts only.
3. **Investment value = last valuation + later flows**, so a deposit shows
   at once.
4. **Return % with the Modified Dietz method** on the average capital.
5. **Recurring series have `auto_post`**: on posts by itself, off leaves
   the occurrence "da confermare" (for amounts that change, like a
   salary). Due dates before the series existed are never posted by
   themselves.
6. **Whose cost a transfer fee is** follows from the accounts' kinds
   (investment involved → that investment's "Spese di gestione"; two cash
   accounts → an expense in its category; two investments → the receiving
   one, changeable). Who pays it is a separate field, the from account by
   default.
7. **Merchant by name** accepted on creation, created if missing.
8. **Export/import of a whole user** as the backup and moving format;
   import only into an empty user.
9. **Uncategorised transactions get `needs_review`** automatically when
   created through the API.
10. **Account subtypes** as listed; they change icons and grouping only,
    never behaviour.
11. **Opening balance** on the account, never a transaction; for an
    investment account it counts as money paid in.
12. **Archived accounts stay in every report** for the dates they held
    money.
13. **The Sankey nets per leaf**, so refunds larger than spending become
    small income leaves and every node balances.
14. **"Messo da parte" = income − expenses**, of which the part that went
    into investments (management costs included) is shown beside it.
15. **SQLite only**, Postgres-friendly SQL, no Postgres target.
16. ~~**The Sure converter**~~ — dropped by the maintainer (2026-11-30): the
    move from Sure is done once, live, at the migration (see "Moving from
    Sure").
17. **"Spese di gestione" are not expenses** (changed by the maintainer,
    issue #15): they sit under the system category Investimenti and, in
    the Sankey, in the Investimenti branch next to the money invested.
    Transfer fees go there, and since issue #107 the costs charged on a
    cash account that name their investment; an investment account's own
    fees, recorded on the account, stay part of its return.
18. **Which system categories, and how strict**: "Investimenti" with
    "Spese di gestione" under it, both server only, never picked by hand
    (issue #15; "Commissioni" dropped); Spese di gestione is chosen in the
    panel only as a management cost of a named investment (issue #107).
    Cashback (issue #110) is the third, top level, assignable by hand too.
    Name and place fixed; colour, icon
    and order editable; no other subcategories. The system categories
    themselves were the maintainer's request.

## Still to design

- Pages not drawn yet: Ricorrenze, Esercenti, an account's page, Profilo,
  Importa ed esporta, the login. The phone layout and the dark theme for
  every page. They are drawn on Doop and approved during the work, before
  their code (CLAUDE.md rule 7): the backend and the drawn pages do not
  wait for them.

## Moving from Sure

The maintainer's existing history comes from Sure, once. There is no
converter in this repository (maintainer, 2026-11-30): the move is done
live at the migration, outside the repository, through the public API
(`POST /import` of a Penny export document into an empty user, or the
ordinary endpoints). Sure's export and anything derived from it never
enter the repository (rule zero).

## Left to the builder

- The Go router, the SQLite driver, the migration tool, how the OpenAPI
  document is produced (written by hand and checked, or generated), the
  React libraries for data fetching, forms and charts, and how the Sankey
  is laid out, as long as the decisions above hold.
- Exact request and response shapes, field names and error codes, within
  the conventions above.
- Database indexes and the internal ids' format.
