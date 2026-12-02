# «Profondità» Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Give the whole app the richer «Profondità» look (canvas frame 60B) and add the Panoramica's small charts, split and groupings.

**Architecture:** The shared look is CSS only (tokens, base, shell, overview hero, phone bar). The Panoramica's additions are pure helpers in `lib/overview.ts` (tested), three tiny SVG components in `components/charts/Spark.tsx`, and changes to `pages/OverviewPage.tsx` that read endpoints which already exist.

**Tech Stack:** React + TypeScript + Vite, vitest, plain CSS.

**Spec:** `docs/superpowers/specs/2026-12-02-depth-style-design.md`

## Global Constraints

- Light and dark, desktop and phone, the five accent colours: every glow, bar and highlight uses `--violet` / `--lav`, never a hard-coded violet.
- The grain is an inline SVG `data:` URL; nothing loaded from outside (CSP `img-src 'self' data:`).
- No server change; no new dependency; money in integer cents.
- Hidden amounts (the eye, `usePrivate`) hide every new number.
- New words go into `it.ts` first and into en, fr, es, de in the same change, with `: string` return types on functions.
- Invented data only in tests and screenshots.

## Review Focus

- A period with fewer than 6 months of history (a new user): small charts draw what exists, no NaN, no crash.
- All months zero (no income): the put-aside ring shows 0%, the bars are empty, no division by zero.
- A year period: the 6 months are the year's last six (or up to today if the year is current).
- An expenses group «others» or «uncategorised» (id null): its 6-month line still sums the right rows.
- Investments negative or no investment accounts: the split bar does not draw negative widths.

---

### Task 1: The shared look

**Files:**
- Modify: `frontend/src/styles/tokens.css` (the three `--sh` lines; new `--glow`, `--sh-card`)
- Modify: `frontend/src/styles/base.css` (body ground, `.card`, `.btn.dark`, the primary `.new-tx`)
- Modify: `frontend/src/styles/shell.css` (`.sidebar`, `.nav a.active`)
- Modify: `frontend/src/styles/overview.css` (`.hero`)
- Modify: `frontend/src/styles/phone.css` (`.phone-nav`, `.pn-tab.active`, `.pn-plus`)

**Interfaces:**
- Produces: CSS custom properties `--sh` (layered shadow; dark: light ring + deep shadow), `--grain` (the `data:` SVG noise) used by `.hero` and `.sidebar`.

- [ ] **Step 1:** `--sh` light = `0 1px 2px rgba(21,21,28,.05), 0 4px 12px rgba(21,21,28,.04), 0 16px 40px -12px rgba(21,21,28,.10)`; dark = `0 0 0 1px rgba(255,255,255,.05), 0 1px 0 rgba(255,255,255,.04) inset, 0 16px 40px -16px rgba(0,0,0,.7)`. `--grain`: an `feTurbulence` fractalNoise SVG (baseFrequency .9) as a URL-encoded `data:image/svg+xml`.
- [ ] **Step 2:** Body ground: two radial gradients of `color-mix(in srgb, var(--violet) 10%, transparent)` (top right) and 6% (bottom left) over `--surface`, fixed.
- [ ] **Step 3:** `.hero`: linear gradient from `--hero` lightened, a radial glow of `--violet` top right (`::before`), the grain (`::after`, opacity .35, `mix-blend-mode: overlay`), deep shadow; its content above both. Same treatment, weaker, on `.sidebar`, plus the active item on a white gradient with a 3px `--lav` bar at its left edge.
- [ ] **Step 4:** `.btn.dark`: gradient `#24242e → #15151c` with inner highlight; `.new-tx` filled with `--violet` (white text, accent shadow). Phone bar: gradient, the active tab's icon with `drop-shadow` of `--violet`, `.pn-plus` on a `--lav` gradient with a soft ring.
- [ ] **Step 5:** `cd frontend && npx tsc -b && npm run build` → no error. Look at Panoramica, Movimenti, Budget, Impostazioni in a browser (desktop and phone, light and dark, accent blue and graphite).
- [ ] **Step 6: Commit** `feat: a richer look with layered shadows, glows and grain` (styles only, staged by name).

### Task 2: Overview helpers

**Files:**
- Create: `frontend/src/lib/overview.ts`, `frontend/src/lib/overview.test.ts`

**Interfaces:**
- Produces:
  - `lastSixMonths(p: PeriodValue, today: string): { from: string; to: string }`: the six months ending with the period's last month, never past today's month.
  - `splitNetWorth(accounts: Pick<Account, 'id' | 'kind'>[], values: { account_id: string; end: number }[]): { cash: number; investments: number }`.
  - `byDay<T extends { date: string }>(items: T[], amount: (t: T) => number): { date: string; total: number; items: T[] }[]` in the items' order.
  - `sparkPoints(values: number[], w: number, h: number): [number, number][]`: x spread over w, y scaled min–max into h (flat line in the middle when all equal; `[]` for none).

- [ ] **Step 1: Write the failing tests**

```ts
expect(lastSixMonths({ kind: 'month', value: '2026-11' }, '2026-12-02')).toEqual({ from: '2026-06-01', to: '2026-11-30' })
expect(lastSixMonths({ kind: 'year', value: '2025' }, '2026-12-02')).toEqual({ from: '2025-07-01', to: '2025-12-31' })
expect(lastSixMonths({ kind: 'year', value: '2026' }, '2026-03-10')).toEqual({ from: '2025-10-01', to: '2026-03-31' })
expect(splitNetWorth([{ id: 'a', kind: 'checking' }, { id: 'b', kind: 'investment' }], [{ account_id: 'a', end: 2279037 }, { account_id: 'b', end: 4154728 }])).toEqual({ cash: 2279037, investments: 4154728 })
expect(byDay([{ date: '2026-12-02', a: -6258 }, { date: '2026-12-01', a: -3800 }, { date: '2026-12-01', a: 2490 }], (t) => t.a).map((d) => [d.date, d.total, d.items.length])).toEqual([['2026-12-02', -6258, 1], ['2026-12-01', -1310, 2]])
expect(sparkPoints([1, 1, 1], 100, 20)).toEqual([[0, 10], [50, 10], [100, 10]])
expect(sparkPoints([0, 10], 100, 20)).toEqual([[0, 20], [100, 0]])
expect(sparkPoints([], 100, 20)).toEqual([])
```

- [ ] **Step 2:** `cd frontend && npx vitest run src/lib/overview.test.ts` → FAIL (module missing).
- [ ] **Step 3:** Implement in `lib/overview.ts`, using `addMonths` / `endOfMonth` from `lib/dates`.
- [ ] **Step 4:** Same command → PASS.
- [ ] **Step 5: Commit** `feat: helpers for the overview's small charts` — folded into Task 3's commit if nothing uses them yet.

### Task 3: Small charts and the net worth card

**Files:**
- Create: `frontend/src/components/charts/Spark.tsx`
- Modify: `frontend/src/components/charts/LineChart.tsx` (prop `glow?: boolean`: a blurred copy of the line under it, `feGaussianBlur` 4)
- Modify: `frontend/src/pages/OverviewPage.tsx` (`NetWorthCard`, `MonthCard`), `frontend/src/styles/overview.css`, the five dictionaries

**Interfaces:**
- Consumes: Task 2's helpers.
- Produces: `SparkLine({ values, color, width, height })`, `SparkBars({ values, color, width, height })` (last bar full, others at .35), `Ring({ bp, size })` (the share in basis points, clamped 0–10000, label hidden when amounts are hidden).

- [ ] **Step 1:** `NetWorthCard`: `<LineChart glow …>`; under the delta, a split bar and two rows Liquidità / Investimenti from `useNetWorthFull({ from: change.at, to: change.at }).data.accounts` through `splitNetWorth` (widths of `max(0, v)`; hidden when investments are 0). New keys `overview.cash`, `overview.investments` (it: «Liquidità», «Investimenti»).
- [ ] **Step 2:** `MonthCard`: `useSummaryMonths(lastSixMonths(period, today()))`; income → `SparkBars` of `income`, expenses → `SparkLine` of `expenses`, put aside → `Ring` of the period's `put_aside_bp`. Keep today's texts.
- [ ] **Step 3:** `npx tsc -b && npx vitest run` → green. Browser: Panoramica with the demo data, month and year, eye on and off.
- [ ] **Step 4: Commit** `feat: small charts in the month tiles and the net worth split` (with Task 2's files if not committed).

### Task 4: Expenses, recurring and latest

**Files:**
- Modify: `frontend/src/pages/OverviewPage.tsx` (`ExpensesCard`, `RecurringCard`, `LatestCard`), `frontend/src/components/charts/Donut.tsx` (stroke 18, gap 1.6), `frontend/src/styles/overview.css`, the five dictionaries

- [ ] **Step 1:** `ExpensesCard`: a box under the ring with Speso (total + refunded), Rimborsato (sum of `refunded`), Netto (total); a desktop-only column with `SparkLine` of the group's six monthly expenses from `useCategoryReport(lastSixMonths(…), 'month')` (a group's value per bucket is `-net` of its top-level row, 0 when positive; «others» sums its members, which `expenseGroups` must expose as `members?: (string | null)[]`; add a test in `expenses.test.ts` that «others» lists its ids); the change cell as a pill (`.d.g` / `.d.r` / `.d.n`). New keys `overview.spent`, `overview.refundedTotal`, `overview.net`, `overview.col6Months`.
- [ ] **Step 2:** `RecurringCard`: the icon becomes a calendar leaf (month short name over the day number) with the category colour kept on the leaf's top band.
- [ ] **Step 3:** `LatestCard`: `byDay(items, amount)` (transfers count 0), a small header per day with `relativeDay` and the day's total, rows under it.
- [ ] **Step 4:** `npx tsc -b && npx vitest run` → green. Browser at desktop and phone, light and dark.
- [ ] **Step 5: Commit** `feat: overview expenses trend, calendar dates and movements by day` with `Closes #184` (or on the last commit of the change).

### Task 5: Finish

- [ ] Retake `docs/images/panoramica.png` with the demo data (desktop, light). README text unchanged unless it describes the look.
- [ ] Update the canvas: frame 60B «in produzione», a frame with screenshots of the real pages.
