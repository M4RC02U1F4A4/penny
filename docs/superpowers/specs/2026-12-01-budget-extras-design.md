# Budget extras and split payments — design

Status: **approved by the maintainer** (2026-12-01), from the Doop frames
named below. Items under "Author's calls" stand until the maintainer says
otherwise. Every example is invented (rule zero).

Four changes, each its own issue:

## 1. Budgets on the overview (frame 41, variant A)

A full-width card "Budget di <mese>" on Panoramica, under the net worth
and month cards, when the user has at least one budget for the current
month:

- left: counts on track / above pace / over;
- right: only the budgets above pace or over, as the rows of the Budget
  page (bar, today's mark, caption, spent of available, left or over);
- when none needs attention: one line, "Tutti gli N budget in linea";
- "Tutti i budget ›" opens /budget. On the phone the same card, one
  column.

Data: `GET /reports/budgets` as the Budget page. No backend change.

## 2. Suggested amount (frame 43, left)

In "Nuovo budget", once category and period are chosen, a box:
"In media X € al <periodo>", with minimum and maximum, a small bar per
period, and "Usa Y" that fills the amount (Y = the average rounded to
the nearest 10 €). Hidden when the category has no spending in those
periods.

Periods looked at: the last 6 months, 4 quarters or 2 years before the
current one; custom budgets get no suggestion. Spent is computed as a
budget's (net of refunds, subcategories included, `counter()` rules).

API: `GET /reports/budgets/suggestion?category=&period=` →
`{periods: [{from, to, spent}], average, min, max, suggested}`.

## 3. History of a budget (frame 43, right)

At the top of "Modifica budget": the last 12 periods of the budget (or
fewer since its start) as bars, available dashed and spent filled (red
when over); a table of the last three with available, spent and the
carry they passed on; one line with the year's total.

API: `GET /budgets/{id}/history?periods=12` → the BudgetStatus of each
period, oldest first (closed ones, and the current one).

## 4. What recurring series cost (frame 44)

A card at the top of Ricorrenze: yearly cost of the active expense
series (each amount times its due dates in the next 12 months), the
monthly average, recurring income and transfers into investments
beside it, the split by category, and the five dearest series with
their monthly and yearly cost. A switch shows the figures per month.
A row opens its series.

API: `GET /recurring/costs` → per active series: `occurrences` and
`total` over the next 12 months from today; totals by kind (expense,
income, transfer to an investment) and by category of expenses.

## 5. One payment split into several expenses (frame 45)

A payment on one account, split into parts with their own category and
amount, like a transfer with its fee: one operation, edited and deleted
as a whole.

- **Model (author's call, mirrors transfers):** a `splits` row (account,
  date, merchant, description, note, external id) and its parts as
  ordinary transactions with `split_id`, each with category and amount.
  The account moves by the sum of the parts; every report, budget and
  event counts each part in its category with no change to them.
- Parts are expenses only (negative), at least two, each non-zero. A
  part cannot be edited or deleted alone (`split_part_read_only`), only
  through the split. A refund of a part is an ordinary transaction.
- Cashback and capital flows are not offered on a split; an event can
  be set on the split and applies to all its parts.
- API: `/splits` CRUD with `parts: [{category_id, amount}]`;
  transactions carry `split_id` and, in lists, the whole `split` like
  `transfer`. Export and import carry splits.
- UI: in the transaction panel, for an expense, the switch "Dividi in
  più spese" with the parts, "Aggiungi una parte" and "Da assegnare";
  saving needs the parts to add up to the amount paid. In Movimenti the
  split shows as one row with its parts under it. Same panel on the
  phone.

## Not now

"Soldi da farsi ridare" (frame 46) is postponed by the maintainer.

## Author's calls

- Suggestion rounding to 10 €, and the 6 / 4 / 2 periods looked at.
- History: 12 periods.
- Recurring costs: next 12 months from today, active series only.
- Split model as above; expenses only; event on the whole split.
