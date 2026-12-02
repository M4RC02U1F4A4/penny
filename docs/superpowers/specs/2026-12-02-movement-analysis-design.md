# Movement analysis — design

Canvas frame «56 · Analisi dei movimenti», ideas A and B (C dropped).

## Why

Movimenti lists what happened; it does not say how a month went. The
maintainer wants a place inside Movimenti to look at the movements more
closely, with charts: where the money went, on which days, how big the
payments are, and how the month compares with the one before and with
the usual.

## What

Movimenti gets a three-way switch next to its filters: **Lista ·
Analisi · Confronta** (maintainer's choice). The period at the top and
the filters Conto, Categoria, Tipo and Esercente apply to all three;
the text search and Stato are list tools and only show in Lista.

**Analisi** (idea A), for the expenses of the period, or the income
when Tipo is Entrate:

- four tiles: the total (with the number of movements), the average per
  day (days of the period, days with movements), the largest movement
  (merchant or description, day), the typical movement (the median: half
  the movements are under it);
- "giorno per giorno": one bar per day, the highest red, the average as a
  dotted line; with a year, one bar per month;
- by merchant: the first 8, with a bar each;
- by day of the week, Monday first;
- how big: the number of movements up to 5, 20, 50, 100, 300 € and over;
- the month at a glance: a calendar, darker where more was spent (a
  month only; hidden for a year).

**Confronta** (idea B):

- the cumulative line of the period against another period (the one
  before by default, any month or year from a picker) and, for a month,
  the pace of the average of the 6 months before (a straight dotted line
  from 0 to that average);
- tiles: this period's total; the other period's total at the same day
  (with the difference and the percentage); for a month, the 6-month
  average and how far this month is from it;
- a sentence on the largest movement: on which day it lifted the line,
  and whether without it the period would be under the average;
- "Dove è cambiato": per top category, this period, the other, the
  difference (green when spent less, red when more) and a bar.

With Tipo Trasferimenti both views say there is nothing to analyse:
transfers are neither income nor expense.

## How (approved: computed by the server)

One new report, `GET /api/v1/reports/movements`, so a script with a
token gets the same numbers (the API is the product) and a year stays
one request.

Query: `from`, `to` (the usual report period, the current month by
default), `kind` = `expenses` (default) or `income`, and the optional
filters `account`, `category` (with its subcategories) and `merchant`.

Response, every amount in integer cents and positive:

- `total`, `count` (movements in that direction, refunds excluded),
  `active_days`;
- `days`: every day of the period with its total;
- `months`: every month of the period with its total;
- `weekdays`: seven totals, Monday first;
- `merchants`: every merchant with its total and count, largest first
  (`merchant_id` null for movements without one);
- `categories`: every top category with its total (`category_id` null
  for the uncategorised);
- `sizes`: the count of movements up to 500, 2000, 5000, 10000, 30000
  cents and over (`up_to` null);
- `largest`: the transaction id, date, amount, merchant and description
  of the largest movement, or null;
- `median`: the typical movement, or null when there is none.

Which movements count is the rule every report already follows: the
counted transactions of `report.Data.counter()` (no transfers between
own accounts, no management costs), drafts left out. They are netted by
category leaf over the period, as in `report.Summarise`: a leaf whose net
is negative is an expense, positive is income. The totals (`total`,
`days`, `months`, `weekdays`, `merchants`, `categories`) add up the
movements of the leaves of the asked direction, so a refund lowers its
day, merchant and category, and with no filter `total` equals the
summary's `expenses` (or `income`) of the same period. `count`,
`largest`, `median` and `sizes` look at the single movements in the
asked direction only (a refund is not a "movement" of an expense).
With filters, the leaves are netted over the filtered movements.

Confronta calls the report three times: the period, the other period,
and the 6 months before (for the average, its `total` / 6). The
cumulative lines come from `days`.

## Decisions taken without the maintainer (cost if wrong)

- The search text and Stato do not apply to the analysis (cheap to add
  the search later as a `q` filter).
- With a year, bars per month and no calendar; no 6-month average in
  Confronta for a year (the other year only).
- The size bands are fixed: 5, 20, 50, 100, 300 €.
- Phone: the same blocks, one under the other; the switch sits under the
  filters.
- The chosen view lives in the address (`?view=analysis|compare`), so
  Back returns to it and a link opens it.

## Non-goals

Idea C (free pivot), saved analyses, exports of the analysis, new
filters.
