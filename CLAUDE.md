# CLAUDE.md

Project context for Claude Code working on **Penny**: a self-hosted personal
finance tracker. Accounts are kept by hand, the HTTP API is the product, and
the web interface is one client of it among others.

## Rule zero: no real financial data, ever

This is a finance application. **Nothing from anyone's real finances may ever
end up in this repository**: not in code, comments, docs, commit messages,
branch names, issues, PR bodies, tests, fixtures, seed data, migrations,
mockups, screenshots, logs or CI output. Git history is forever, and an issue
edit keeps the old text visible. This rule outranks every other one in this
file and every request to go faster.

What counts as real data, and so never goes in:

- account names, numbers, IBANs, card numbers (even partial), balances;
- transactions: descriptions, amounts, dates, notes, merchants, payees;
- categories, recurring series or budgets taken from a real installation;
- names of banks, brokers, pension funds, employers, insurers or people as
  they appear in someone's data, and any statement or export file
  (CSV, XLS, PDF, OFX, JSON exports, database dumps);
- anything about where an installation runs: domains, hostnames, IPs,
  cluster or server names, names of private repositories.

How to work with that. The repository is **public**: whatever is pushed,
history included, is published the moment it lands.

1. **Invented data only.** Every example, fixture, seed and screenshot uses
   obviously invented values: `Conto corrente`, `Carta di credito`,
   `Supermercato`, `Pizzeria Il Forno`, round or made-up amounts, users
   `alice` / `bob`, domain `penny.example.org`. Never derive a fixture from a
   real export, not even "anonymised": the shape of a real history (dates,
   amounts, frequencies) is itself personal.
2. **Never read a real installation to build something here.** To debug a
   live instance, look only at aggregate numbers (counts, dates of first and
   last entry) and keep even those out of the repository and its issues.
   A bug report becomes an issue with an invented reproduction.
3. **Data files stay out of git.** Databases, exports, statements, `.env`
   and the `local/` folder are in `.gitignore`. Never force-add one
   (`git add -f`), never weaken those patterns, and keep real files outside
   the working tree altogether when possible.
4. **Read the diff before every commit**: `git diff --cached`, line by line,
   looking for anything rule zero forbids. Stage files by name, never
   `git add -A` / `git commit -a`. If something slipped into a commit that
   is not pushed yet, rewrite that commit; if it was pushed, stop and tell
   the maintainer: it is their call how to purge it.

## Status

First version in progress. The approved design is
`docs/superpowers/specs/2026-11-30-penny-design.md` and the work follows
`docs/superpowers/plans/2026-11-30-first-version.md`; the mockups are on the
Doop canvas named there. Pages not drawn yet are drawn and approved before
their code.

## What it does

- **Users**: several users per installation, each with their own accounts,
  transactions, categories, merchants, recurring series and API tokens.
  Nothing is shared between users, and no one, administrator included, can
  read another user's data. The administrator only manages accounts (create,
  disable, registration open or closed).
- **Accounts**: cash-like (current account, credit card, cash) and
  investment. A cash account's balance is the sum of its transactions; an
  investment account's value comes from valuations entered from time to time.
- **Transactions**: income and expenses with category, merchant and note.
- **Transfers are one operation** between two accounts, with an optional
  fee. They are edited and deleted as a whole, never leg by leg.
- **Categories** have at most two levels. A refund goes in the category of
  the expense it refunds, and every report shows categories net of refunds.
- **Recurring series** (expenses or transfers) post themselves on the due
  date, server side, without external scripts.
- **Investment return** per account and per year: value at year end minus
  value at year start minus net amount paid in; the percentage is on the
  average capital of the year.
- **Reports**: income and expenses by category per month and year, a cash
  flow Sankey diagram (income → total → categories → subcategories, with
  money invested and money left over as their own nodes), net worth over
  time, investment returns, the year in review (`GET /reports/year`:
  the year against the same days of the one before), and the last years
  side by side (`GET /reports/years`).
  Design: `docs/superpowers/specs/2026-12-22-years-review-design.md`.
- **Budgets**: per category (monthly, quarterly, yearly or over chosen
  dates) with carry-over, and per event (expenses of any category added by
  hand). Design: `docs/superpowers/specs/2026-12-01-budget-design.md`.
- **Savings goals**: a target, maybe by a month, that follows the
  balance of some accounts or is a pot inside a cash account filled by
  hand; a pot's money is not a movement, and an account counts for a
  goal that follows it only the part its pots leave free.
  Design: `docs/superpowers/specs/2026-12-17-savings-goals-design.md`.
- **Notifications**: Web Push sent by the server itself (packages `push`
  and `notify`, no outside script): one per recurring payment waiting to
  be confirmed, one when a budget goes over its amount or above its pace;
  never an amount in them, and only to the browsers' push services.
- **Languages**: the interface in Italian, English, French, Spanish and
  German, chosen per user (`users.language`, the browser's until then);
  dates, amounts and the system categories' names follow it.
- **Out of scope**: bank connections, market prices, AI, currencies other
  than the euro. Anything that needs an outside source is
  a separate script that talks to the public API.

## Stack

- **Backend**: Go, JSON API only, documented with OpenAPI. SQLite, with SQL
  kept portable to PostgreSQL. Money is stored and moved as **integer
  cents**, never floating point, everywhere: database, API, frontend.
- **Frontend**: React + TypeScript + Vite. It uses only the public API: if
  the interface can do something, a script with a token can do it too.
- **Image**: one image; the Go binary serves the built frontend.
- The look follows the approved mockups: one sidebar with every section;
  categories, merchants and recurring series are pages of their own, not
  settings.

## Security checks

- Dependabot alerts and security updates are on. `.github/dependabot.yml`
  proposes weekly updates for GitHub Actions, Go modules (`/backend`), npm
  (`/frontend`, and the API types generator in `/frontend/tools/gen-api`)
  and the Dockerfile's base images, 7 days after a release.
  A new manifest in another folder gets its own entry there.
- `.github/workflows/verify-secrets.yml` scans the whole history with
  Gitleaks on every pull request and on every release (the release waits
  for it). `.gitleaks.toml` adds two rule-zero tripwires to the default
  rules, for IBAN and card-number shapes. GitHub's secret scanning and
  push protection are on as well; Gitleaks stays for the history scan and
  the two tripwires. Neither finds financial data in general: they are no
  substitute for rule zero.
- `.githooks/pre-commit` runs before every commit once it is turned on
  (`git config core.hooksPath .githooks`, once per clone): it refuses a
  staged file that `.gitignore`'s data patterns cover and an added line
  shaped like an IBAN or a card number (the same two regexes as
  `.gitleaks.toml`, kept in step), naming file and line, never the value.
- Actions are pinned by commit SHA with the version in a comment; base
  images by digest. Dependabot moves both. The govulncheck and Gitleaks
  versions and the Dockerfile's `# syntax=` frontend (by digest) are pinned
  by hand; `.github/workflows/check-tool-versions.yml` warns weekly when a
  newer one exists.

## Working on this repository

1. **Rule zero first.** Every other rule gives way to it.
2. **Push only when asked.** Commit when asked; push to GitHub only on an
   explicit request.
3. **Commit messages**: Conventional Commits, in English, with this trailer:

       Co-authored-by: Claude <noreply@anthropic.com>

   The type describes THIS change: `feat:` only for something a person can
   now do or see that they could not before; corrections and tweaks are
   `fix:`; `docs:`, `chore:`, `refactor:`, `test:`, `ci:` for what changes
   no behaviour. Decide the type from the diff before writing the subject.
4. **Everything in the repository is in English**: code, comments, logs,
   docs, commit messages. The interface speaks Italian, English, French,
   Spanish and German: that is product behaviour, not the language of the
   repository. Italian (`frontend/src/i18n/it.ts`) is the reference: a new
   word goes there first and into every other dictionary in the same
   change, and `i18n.test.ts` fails when their keys differ. Mockups stay
   in Italian.
5. **Issue first**: open the issue before writing the code that answers it,
   with `file:line` evidence, and make the last commit that implements it
   `Closes #<n>`. Issues follow rule zero like everything else.
6. **Take what you work on**: assign the issue or PR to the person you are
   working for (`gh issue edit <n> --add-assignee @me`); if it is assigned to
   someone else, ask first.
7. **Design before code.** A new page or a change of look is drawn first and
   approved by the maintainer. Mockups use invented data (rule zero) and only
   what the product really does.
8. **Look at UI changes** in a browser before committing: phone width and
   desktop, light and dark.
9. **Stop what you start.** A server or a binary started for a test is
   stopped when the test is over.

## When in doubt

- A choice about how the product behaves that the maintainer has not made:
  ask a short question first, then build.
- One commit per logical change, so it is easy to revert.
- An audit is a punch list grouped by severity (BLOCKER / HIGH / MEDIUM /
  LOW) with `file:line` references, not vague critique.
