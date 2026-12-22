# The last years side by side — design

Canvas frames «86A2 · Ultimi anni» (computer and phone), approved on 22
December 2026 with one change: the table of the categories comes before the
net worth bar.

## Why

Anno tells one year against the one before. The maintainer wants the last
years together, how many of them being their choice: how much was put aside
each year, where the money went over time, and where today's net worth comes
from (the net worth grows by more than what was put aside, and no page says
why).

## Goals, non-goals

- One read-only tab of Resoconti, **Anni**, after Anno, and one API call
  that returns all of it.
- Non-goals: anything to enter or set; a card in the year's story (frame
  86D, maybe later).
- Anti-goal: a number that disagrees with the report it comes from.

## Approaches

Four drawings: A years side by side (columns and a table), B a timeline of
the net worth, C the average month then and now, D a card in the story.
Chosen: A, without its two cards of records and usual merchants, with the
net worth bar of B and the «out of every 100 €» of C in their place.

For the data: one new endpoint, `GET /reports/years` (chosen), or one
`/reports/year` per year from the page. The second would load everything
once per year and leave the breakdown of the net worth to TypeScript, where
no script can use it.

## The API

`GET /reports/years?from=2022&to=2026`, scope `data`. `to` defaults to the
current year, `from` to four years before `to`. A year after the current
one or before 1900, or `to` before `from`, is 422 on its field; so is a
span of more than 50 years, as for the other reports.

```
from, to                       // the first and the last day
partial                        // the last year is the current one, up to today
compare: null | { from, to }   // the first and the last whole years
summary                        // the sum of the years', so the columns add up to it
years: [{ year, from, to, partial, summary, net_worth,
          investments: null | { gain, return_bp } }]
net_worth: { start, end, opening, gain, fees }
categories: [{ category_id, spent: [one per year], total }]
```

- **net_worth**: `end = start + summary.put_aside + opening + gain − fees`,
  always. `opening` is the opening balances of the accounts opened in the
  window, `gain` what the investments gained (the sum of the years'),
  `fees` the management costs. A contribution paid into an investment from
  outside is income, so it is in `put_aside`.
- **compare**: a year is whole when it is over and the first account was
  open on its 1 January. Fewer than two whole years: null, and no change
  is shown. Without this, in March the current year would look like a
  collapse.
- **categories**: top-level ones (null: uncategorised) that were an expense
  in some year, net of refunds, largest total first.

## The page

- **How many years**: 3, 5, 10, Tutto. Only the choices shorter than the
  history show, besides Tutto; with nothing to choose, no control. The
  choice is remembered in the browser; the first time, 5.
- **Hero**: what was put aside in the window and its share of income; the
  share of the first and of the last year; income, expenses (with their
  change between the compared years), net worth from start to end, the best
  year. On the right a column per year, as high as its income: expenses and
  what was put aside; a year that spent more than it earned shows the
  excess in red.
- **Where it went, year by year**: the first six categories and «Altre N»,
  a cell per year, darker the more that category took that year among its
  own years. A year opens Anno, a cell opens Movimenti on that category and
  year. On a phone a row is a strip of squares and opens on its amounts.
- **Where today's net worth comes from**: a bar with what was there, what
  was put aside, what the investments gained and, when there are any, the
  opening balances. What lowers it (a loss, the management costs, more
  spent than earned) is listed under the bar in red, not drawn.
- **Investments**: gain and return per year; only with investments.
- **Out of every 100 € that came in**: the first five categories, the
  others, what was put aside, rounded so that they make 100. A year that
  spent more than it earned fills the bar with its expenses and says by how
  much it went over.

Hidden amounts: amounts masked, percentages shown, as in Anno. The CSV has
one row per year. Words in the five languages, Italian first.
