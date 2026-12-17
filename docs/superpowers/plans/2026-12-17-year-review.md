# Year in review Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `GET /reports/year` and a fifth Resoconti tab, Anno, that shows it (issue #235).

**Architecture:** A pure `report.Year` assembles the review from one
`report.Data` load with the existing report functions, plus recurring cost
per series, the movement count and budgets per period. The API handler
loads data and budgets and writes it; the page renders it as frame 78A.

**Tech Stack:** Go (backend/internal/report, api, store), OpenAPI 3.1,
React + TypeScript + TanStack Query, vitest.

**Spec:** `docs/superpowers/specs/2026-12-17-year-review-design.md`

## Global Constraints

- Money is integer cents everywhere; percentages are basis points (`_bp`), null when the denominator is 0.
- Rule zero: fixtures and screenshots use invented data only (Conto corrente, Carta di credito, Supermercato, Pizzeria Il Forno, alice).
- Every new UI word goes into it, en, fr, es, de in the same change; `i18n.test.ts` checks the keys.
- The repository is in English; mockups and UI copy follow the dictionaries.
- `year` after the current one or before 1900: 422 `invalid` on `year`.

## Review Focus

- The current year of a leap year compared with the year before: 29 February maps to 28 February; test in Task 2.
- A year with no data: every list empty, shares null, no division by zero; test in Task 2.
- A series that brings income (a salary) or a transfer series: only counted expenses cost; a transfer series costs only its fee; test in Task 2.
- Uncategorised expenses: category_id null in categories, rendered as «Senza categoria»; test in Task 2 and Task 4.
- Hidden amounts: amounts masked, counts and percentages shown; checked in the browser in Task 5.

---

### Task 1: Txn knows its series

**Files:**
- Modify: `backend/internal/report/data.go:30-54` (Txn)
- Modify: `backend/internal/store/reportdata.go` (query), `backend/internal/store/transactions.go:761` (new `seriesOf` beside `fromSeries`)
- Modify: every `Recurring:` use in `backend/internal/report` (budgets pace)

**Interfaces:**
- Produces: `Txn.SeriesID *string`; `Txn.Recurring` removed, callers use `t.SeriesID != nil`.

- [ ] Add `seriesOf`: `COALESCE((SELECT o.series_id FROM occurrences o WHERE o.transaction_id = t.id AND o.user_id = t.user_id), (SELECT o.series_id FROM occurrences o WHERE t.transfer_id IS NOT NULL AND o.transfer_id = t.transfer_id AND o.user_id = t.user_id LIMIT 1))`, load it into `SeriesID`.
- [ ] `go test ./...` in backend: PASS (budget pace tests cover the rename).

### Task 2: report.Year

**Files:**
- Create: `backend/internal/report/year.go`, `backend/internal/report/year_test.go`

**Interfaces:**
- Consumes: `Summarise`, `SummariseMonths`, `Categories(d, p, "")`, `AccountValues`, `Returns`, `ReturnsAll`, `Movements`, `BudgetHistory`.
- Produces: `func YearPeriods(year int, today civil.Date) (cur, prev Period, partial bool)` and `func Year(d Data, defs []BudgetDef, due []Due, year int, today civil.Date) YearReview`, JSON as the spec's API section (`year, from, to, partial, previous{from,to}, summary, previous_summary, months, net_worth{start,end}, categories[{category_id,spent,previous}], investments|null{paid_in,gain,return_bp,fees,accounts[{account_id,gain,return_bp}]}, recurring{total,series[{series_id,total}],new[]}, movements{count,merchants,top_merchants[{merchant_id,count,total}]}, budgets{items[{budget_id,periods,over}]}, cashback`). Slices never nil.

- [ ] Tests with `newBook()`:
  - `TestYearPeriods`: (2026, today 2026-11-30) → 2026-01-01..2026-11-30, prev 2025-01-01..2025-11-30, partial; (2025, same today) → whole years, not partial; (2028, today 2028-02-29) → prev to 2027-02-28.
  - `TestYearEmpty`: empty book → categories, series, new, top_merchants, budgets.items empty non-nil; investments null when no investment account.
  - `TestYearFigures`: categories spent/previous and order; uncategorised as null; recurring: an expense series (two postings) costs their sum, an income series is absent, a transfer series costs only its fee; a series first posted in the previous year is not new; movements count counts a transfer once and its legs not again; cashback sums the Cashback system category; budgets: a monthly budget over in 2 of 11 months → periods 11, over 2.
- [ ] Implement; `go test ./internal/report/`: PASS.

### Task 3: GET /reports/year

**Files:**
- Modify: `backend/internal/api/reports.go`, `backend/internal/api/routes.go:112-119`, `backend/internal/api/openapi.yaml` (path after /reports/investments, schema `YearReview` in components)
- Test: `backend/internal/api/reports_test.go`
- Regenerate: `frontend/src/api/schema.d.ts` (`npm run gen:api`)

- [ ] `TestReportYear`: alice with Conto corrente, a 2025 and a 2026 expense in Spesa, a recurring series; `/reports/year?year=2026` → partial true, to 2026-11-30, categories[0] spent and previous, recurring total; `?year=2027` and `?year=abc` → 422 on `year`; no `year` → 2026.
- [ ] Handler: data up to today, budgets via `store.LoadBudgets`; route with scope `Data`.
- [ ] `go test ./...` PASS (TestOpenAPIMatchesRoutes included); `npm run gen:api`; `npx tsc --noEmit` clean.
- [ ] Commit `feat: GET /reports/year, the whole year in one call`.

### Task 4: the Anno tab

**Files:**
- Create: `frontend/src/pages/reports/YearTab.tsx`, `frontend/src/pages/reports/year.ts` (pure helpers), `frontend/src/pages/reports/year.test.ts`
- Modify: `frontend/src/pages/ReportsPage.tsx` (Tab, picker years only), `frontend/src/components/period.tsx` (`yearsOnly` on PeriodPicker and PeriodBar), `frontend/src/api/types.ts`, `frontend/src/api/queries.ts` (`useYearReview(year: string)`), `frontend/src/styles/reports.css`, `frontend/src/i18n/{it,en,fr,es,de}.ts` (`reports.tabs.year`, `reports.year.*`)

**Interfaces:**
- `topCategories(items, n = 5): { shown, others: { count, spent, previous } | null }`
- `monthBars(months, year): { start, put_aside: number | null }[]` — always 12, null for months not reached.
- `changeBP(now, before): number | null`
- `yearCSV(review): string` — header month, income, expenses, put aside, invested, left over.

- [ ] `year.test.ts`: topCategories folds 7 into 5 + «Altre 2» with summed spent; monthBars pads a partial year to 12 with null; changeBP(110, 100) = 1000, (5, 0) = null; yearCSV has 1 + months rows.
- [ ] Build the tab as frame 78A (hero, Dove sono andati, Investimenti, three cards), phone one column; amounts through `formatCents` and privacy like the other tabs; categories link `/movimenti?category=<id|none>&from=&to=`.
- [ ] `npx tsc --noEmit` clean; `npx vitest run` PASS.

### Task 5: look, record, commit

- [ ] Test server on a fresh port, invented data for 2025 and 2026 (seed script in the scratchpad); check the tab on desktop and phone, light and dark, with hidden amounts; stop the server.
- [ ] Doop: an archive frame for the shipped tab beside 77; mark 78A as built in its name.
- [ ] Commit `feat: the Anno tab in Resoconti, the whole year at a glance` with `Closes #235`, after `git diff --cached`.
