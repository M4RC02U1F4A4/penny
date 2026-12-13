# Movement analysis Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Movimenti gets Analisi and Confronta views next to the list, fed by a new `/reports/movements` report (issue #180).

**Architecture:** A pure `report.Movements(d, p, f)` in the `report` package computes every aggregate from the rows the store already loads (plus id, merchant and description); the API exposes it with its filters. The frontend asks that report once per period shown and draws the blocks with CSS bars and two small SVG charts.

**Tech Stack:** Go (report, store, api packages), OpenAPI, React + TypeScript + TanStack Query, Vitest.

**Spec:** `docs/superpowers/specs/2026-12-02-movement-analysis-design.md`

## Global Constraints

- Rule zero: invented data only in tests, fixtures, screenshots (alice, Conto corrente, Supermercato, Pizzeria Il Forno).
- Money is integer cents everywhere; every amount in the response is positive.
- With no filter, `total` equals `report.Summarise(d, p).Expenses` (or `.Income` for `kind=income`).
- Size bands: up to 500, 2000, 5000, 10000, 30000 cents, then over (`up_to` null).
- Weekdays Monday first.
- Interface text: a new key goes into `it.ts` first and into en, fr, es, de in the same change.
- `openapi.yaml` describes the route (TestOpenAPIMatchesRoutes); `npm run gen:api` refreshes `schema.d.ts`.
- Look at the UI at phone and desktop width, light and dark, before committing.

## Review Focus

- A period with no movements: zero totals, `largest` and `median` null, every day still listed — the views show their empty state, not NaN.
- A refund larger than the day's expenses: a day's total may go below zero; the bars must not draw upward from a negative.
- Filters naming another user's account, category or merchant: no data leaks (filter by id within the caller's rows only), 200 with zeros.
- `kind` other than expenses/income: 422 `invalid`.
- A year period: 365/366 days, 12 months; the client draws months and hides the calendar.

---

### Task 1: report.Movements

**Files:**
- Create: `backend/internal/report/movements.go`, `backend/internal/report/movements_test.go`
- Modify: `backend/internal/report/data.go` (Txn gains `ID`, `MerchantID *string`, `Description string`), `backend/internal/store/reportdata.go` (select them)

**Interfaces:**
- Produces: `type MovementFilter struct { Kind string; Account, Category, Merchant string }` (Kind "expenses"|"income"); `func Movements(d Data, p Period, f MovementFilter) MovementReport`; `MovementReport` with JSON fields `total, count, active_days, days[{date,total}], months[{start,total}], weekdays[7]int64, merchants[{merchant_id,total,count}], categories[{category_id,total}], sizes[{up_to,count}], largest{transaction_id,date,amount,merchant_id,description}|null, median|null`.

- [ ] Test `TestMovementsMatchSummary`: a book with expenses, a refund, income and a transfer in November 2026; `Movements(... "expenses")` total == `Summarise(...).Expenses`; same for income.
- [ ] Test `TestMovementsBreakdowns`: days/months/weekdays/merchants/categories/sizes/count/active_days/largest/median on a small invented book (Supermercato 62,58 on a Wednesday, Pizzeria Il Forno 35,00, refund 10,00 of the Spesa leaf).
- [ ] Test `TestMovementsFilters`: account, category (parent includes children), merchant; an unknown id gives zeros.
- [ ] Test `TestMovementsEmpty`: no movements → total 0, every day listed, largest and median nil.
- [ ] Implement; median of an even count is the lower middle (no fractions of a cent).
- [ ] `go test ./internal/report/ ./internal/store/` green; commit `feat: movements report in the report package`.

### Task 2: GET /reports/movements

**Files:**
- Modify: `backend/internal/api/reports.go`, `backend/internal/api/routes.go`, `backend/internal/api/openapi.yaml`
- Test: `backend/internal/api/reports_test.go`

- [ ] Test `TestMovementsReport`: alice's invented movements; `/reports/movements?from=2026-11-01&to=2026-11-30` total equals `/reports/summary` expenses; `kind=income`; `kind=x` → 422; bob sees zeros with alice's account id as filter.
- [ ] Implement handler (period, kind default expenses, filters), route, OpenAPI schema; `go test ./...` green; commit.

### Task 3: frontend data and pure helpers

**Files:**
- Modify: `frontend/src/api/types.ts` (`MovementReport`), `frontend/src/api/queries.ts` (`useMovementReport(p: Period & MovementFilter, enabled?)`), `frontend/src/api/schema.d.ts` (gen:api)
- Create: `frontend/src/lib/analysis.ts`, `frontend/src/lib/analysis.test.ts`

**Interfaces:**
- `cumulative(days: {date,total}[]): number[]`
- `paceLine(average: number, n: number): number[]` (straight line 0→average over n days)
- `categoryDeltas(now: Cat[], before: Cat[]): {category_id, now, before, diff}[]` sorted by |diff| desc
- `atSameDay(days, day: number): number` (cumulative of the other period up to day n, clipped to its length)
- `bars(r: MovementReport, year: boolean): {label, value, highest}[]`

- [ ] Tests for each helper with invented numbers; implement; vitest green; commit.

### Task 4: the views and the switch

**Files:**
- Create: `frontend/src/pages/movements/AnalysisView.tsx`, `frontend/src/pages/movements/CompareView.tsx`, `frontend/src/styles/analysis.css`
- Modify: `frontend/src/pages/TransactionsPage.tsx` (switch `?view=`, hide search/Stato outside Lista), i18n ×5

- [ ] Analisi: tiles, day bars with average line, merchants top 8 (names from `useMerchants`), weekdays, sizes, calendar (month only); empty and transfer states.
- [ ] Confronta: compare picker (default previous period), cumulative SVG with 2 lines + pace, tiles, sentence, «Dove è cambiato».
- [ ] tsc + vitest green; browser check phone/desktop, light/dark with the demo export; commit `feat: analyse and compare the movements in Movimenti` with `Closes #180`.

### Task 5: docs and canvas

- [ ] README feature list and design spec mention the analysis; Doop frame 56 renamed «in produzione»; push, release, bump the image in the deployment's own repository.
