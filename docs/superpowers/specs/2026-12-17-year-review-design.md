# Year in review — design

Canvas frames «78A · Riepilogo dell'anno — Scheda Anno nei Resoconti» and
«78B · Racconto a schede», both approved; the maintainer chose to build A
first and B on top of it.

## Why

Every report answers one question about one period. At the end of a year
(and during it) the maintainer wants the year in one place: how much was
put aside, where the money went, how the investments did, what the
recurring payments cost, how the budgets held. No new number to enter:
only what Penny already knows, gathered.

## Goals, non-goals

- One read-only page of the year, with the year before beside it.
- One API call that returns all of it, so a script with a token gets the
  same review, and 78B tells the same numbers.
- Non-goals: anything to enter or set; comparisons other than with the
  year before; a share card or image export.
- Anti-goal: a number that disagrees with the report it comes from. Every
  figure is computed by the same functions as the report that already
  shows it (summary, categories, net worth, returns, budgets).

## Approaches

1. **One new endpoint, `GET /reports/year`** (chosen). The server
   computes everything from one load of the user's data, with the
   previous period beside it. 78B and scripts reuse it. The three figures
   no endpoint has today (cost per recurring series, movements entered,
   budgets over a year) need server work in any case.
2. Compose the existing endpoints in the page (about ten calls, one per
   budget for its history). Rejected: the three missing figures are not
   there, and the logic would live in TypeScript where no script can use
   it.

## The API

`GET /reports/year?year=2026`, scope `data` like the other reports.
`year` defaults to the current one; a year after the current one, or
before 1900, is `422 invalid` on `year`.

The period is the whole year, or 1 January to today for the current
year (`partial: true`). The comparison period is the same days one year
earlier (29 February becomes 28 February).

```
year, from, to, partial,
previous: { from, to },
summary, previous_summary           // Summary, as /reports/summary
months: [{ start, summary }]        // as /reports/summary?by=month
net_worth: { start, end }           // sum of AccountValues: end of the day
                                    // before from, and at to
categories: [{ category_id, spent, previous }]
    // top-level categories (and the uncategorised, null) that were an
    // expense in either period: spent = −net of the parent with its
    // subcategories, net of refunds, positive; largest spent first
investments: null | {
    paid_in, gain, return_bp, fees, // ReturnsAll's year entry
    accounts: [{ account_id, gain, return_bp }]  // Returns' year entry,
                                                  // largest gain first
}
recurring: {
    total,                          // what the series took: −sum of the
                                    // counted expenses they posted
    series: [{ series_id, total }], // each series that took something,
                                    // largest first
    new: [series_id]                // series whose first posting ever
                                    // falls in the period
}
movements: {
    count,                          // transactions dated in the period,
                                    // drafts out, a transfer counted once
    merchants,                      // distinct merchants of those
    top_merchants: [{ merchant_id, count, total }]
        // the three with most expenses (count), from the movements
        // report's merchants of the period
}
budgets: {
    items: [{ budget_id, periods, over }]
        // category budgets with a period overlapping the review; periods
        // is how many, over how many ended (or are now) with left < 0
}
cashback                            // what came in under the system
                                    // category Cashback, any account
```

Server pieces:

- `report.Txn` gains `SeriesID *string` (the series that posted it, a leg
  of a transfer included), loaded with the existing `fromSeries` lookups;
  `Recurring` becomes `SeriesID != nil`.
- A pure `report.Year(d, defs, due, year, today)` assembles the review
  from the existing functions plus three small new ones (recurring per
  series, movement count, budgets over periods).
- The OpenAPI document describes the endpoint and its schema; the
  generated types are refreshed.

## The page (78A)

A fifth tab **Anno** in Resoconti, after Patrimonio. The period picker
shows years only on this tab (the year of a month already picked); the
phone bar steps by year.

From the top, as the frame:

- **Hero** (dark, the same treatment on both themes): «Il tuo 2026 ·
  1 gennaio – 31 dicembre» (or «– 17 dicembre» when partial), the amount
  put aside, its share of income, and last year's share and difference.
  Three tiles: income, expenses (each with the change), net worth (start →
  end). On the right the bars of what was put aside each month, a negative
  month below the line in red, and a line naming the best month and the
  months that went negative. Future months of the current year are empty
  slots.
- **Dove sono andati**: the first five categories with bar, amount and
  change on the year before; the rest folded into «Altre N». A category
  opens Movimenti on it and on the review's dates.
- **Investimenti** (only with investment accounts): paid in, gain and
  return; one row per account.
- Three cards:
  - **Ricorrenze**: total, how many series, share of expenses; the two
    costliest; the new ones as pills.
  - **Movimenti ed esercenti**: count, distinct merchants, the top three
    with count and total.
  - **Budget**: «N su M rispettati»; the ones over with «oltre in X
    periodi su Y» (a monthly budget says «mesi»); cashback received.
    Without budgets the card shows cashback only.
- The note under the frame about «a oggi» becomes a muted line when
  partial: «Fino a oggi, confrontato con lo stesso periodo del 2025».

Hidden amounts (privacy) hide every amount, as elsewhere; counts and
percentages stay. The CSV button exports the months (month, income,
expenses, put aside, invested, left over), like Andamento mensile.

Phone: the same blocks in one column; the hero's chart goes under the
tiles.

Words go into all five dictionaries, Italian first.

## The story (78B, issue #236)

The same numbers, one card at a time, from the same `/reports/year`.

- **When**: from 15 December to 31 January; in January it tells the year
  just ended. Panoramica shows a notice above its cards that opens the
  story; its × hides it for that year (kept in the browser). The Anno
  tab of that year has a button to open it again while the period lasts.
- **Hidden amounts**: neither the notice nor the button shows.
- **Look**: always dark, the hero's ground. Full screen on the phone, a
  phone-sized window over a scrim on a computer. Segments on top, × to
  close; a tap or click on the right third goes forward, on the left
  third back; ←, → and Esc do the same.
- **Cards**, a card left out when it has nothing to tell:
  1. put aside: amount, share of income, the year before, the twelve
     bars, the best month;
  2. where it went: expenses and their change, the first four
     categories, the biggest rise and fall;
  3. investments (with investment accounts): gain, return, paid in, the
     best account, net worth from start to end;
  4. recurring (with series): total, share of expenses, the three
     costliest, the new ones;
  5. budgets (with budgets): kept out of all, the ones over;
  6. the year in numbers: movements entered, the most frequent merchant,
     recurring, budgets kept, cashback; a link to the Anno tab of that
     year (`/resoconti?tab=year&year=2026`).

## Calls made without the maintainer

- Budgets are judged per period («oltre in 3 mesi su 12») rather than
  by an amount, because carry-over makes a summed overspend count the
  same euros twice.
- «Movimenti inseriti» counts every non-draft transaction once and a
  transfer once (its fee is part of it).
- A series is «nuova» when its first posting ever is in the period, not
  by its start date, so a series created late with past postings is
  judged by when it really started costing.
