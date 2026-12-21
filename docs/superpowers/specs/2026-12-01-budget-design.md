# Budgets — design

Status: **approved by the maintainer** (2026-12-01). Items under
"Author's calls" stand until the maintainer says otherwise.

Every example in this document is invented (rule zero, `CLAUDE.md`).
Mockups: Doop canvas `SMC8Ficd94`, frames 36 (desktop page, chosen
variant A), 38 (event page, "Nuovo budget" and "Nuovo evento" dialogs,
the Evento field, multi-selection in Movimenti), 39 (phone) and 40
("Modifica budget", "Modifica evento"). Frame 37
(variant B) was discarded.

## Intent

The maintainer wants two things Penny cannot do today:

1. **A spending limit on a category**, for a month or another period, to
   see during the period whether spending is on track and, at the end,
   how it went. What is left over (or overspent) can carry to the next
   period.
2. **A budget for an event**, such as a holiday or a house move: one total
   for expenses of many categories (flights, hotel, restaurants, fuel),
   with the expenses added to the event by hand.

The original design left budgets out "for now"; this design adds them
within the same rules: the API is the product, amounts are integer cents,
every figure is net of refunds, and nothing is stored that can be
computed from the transactions.

## Goals

- A budget on any category, monthly, quarterly, yearly or over chosen
  dates, showing spent, left and where spending should be by today.
- Carry-over between periods, in both directions, switchable per budget.
- Events with a total, optional dates, and transactions of any category
  added and removed by hand.
- Everything available to a script with a token, like the rest of Penny.

## Non-goals

- Envelope budgeting (assigning income to categories each month).
- Automatic assignment of transactions to events by date or category.
- Alerts or notifications outside the page.
- Budgets on income categories, on accounts, or on transfers.

## Anti-goals

- Stored figures that go stale: editing a September transaction must
  change December's carry-over without any extra step.
- A transaction silently counted in an event the user did not put it in.
- Budgets that change how the existing reports compute anything.

## Approaches

1. **Computed on every request (chosen by the maintainer).** Store only
   the definition of a budget and the history of its amounts; compute
   spent, carry-over and status from the transactions each time, walking
   the periods from the budget's start, like the reports already do from
   `report.Data`. Always consistent after edits to past transactions;
   cost is a few milliseconds for one person's data.
2. **Closed periods stored.** Save each period's spent and carry-over at
   its end. Faster to read, but wrong after an edit to an old transaction
   unless a recomputation is added. Rejected.
3. **Envelopes.** A different product (money assigned from income);
   rejected as not what the maintainer asked for.

For events there was one sensible way: a nullable `event_id` on
transactions. A transaction belongs to at most one event; several would
make totals ambiguous, and the interface adds to one event at a time.

## Decided by the maintainer

- Two kinds of budget: per category (monthly or with a set period) and
  per event (mixed expenses).
- Carry-over exists from the first version.
- Transactions join an event **by hand** only (option A): the Evento field
  of the transaction panel, and adding several at once. No automatic
  matching, no suggestions.
- Desktop layout: **variant A** (frame 36) — one row per category budget
  with a bar and a mark for today, events in a column on the right.
- Calculation: approach 1 above.
- Cashback stays out of events: it is an extra.

## Domain model

### Category budgets

A category budget belongs to one user and one category; **at most one
live budget per category**: an archived budget, or a custom one whose end
has passed, does not count, so a category can get a new budget after
one of those without losing its history. Fields:

- `category_id` — any category except system ones (Investimenti, Spese di
  gestione, Cashback). Categories have no income/expense kind, so nothing
  else is refused: a budget on a category that only receives money simply
  shows a negative spent. A budget on a parent covers the parent's own transactions and
  all its subcategories; a subcategory may have its own budget as well,
  independent of the parent's.
- `period` — `month`, `quarter` (calendar quarters), `year` (calendar
  year) or `custom`.
- `start` — for repeating periods, the first day of the first period the
  budget applies to (always a period start: 1 Dec 2026, 1 Oct 2026…).
  For `custom`, `start` and `end` are the chosen dates, inclusive; a custom
  budget covers one period only and never repeats.
- `amounts` — the history of the amount per period: a list of
  `(from, amount_cents, reset_carry)`, `from` being a period start, the
  first entry's `from` equal to `start`. The amount of a period is the
  last entry whose `from` is on or before the period's start. Changing
  the amount from the interface adds an entry from the **next** period
  (the current one keeps its amount); the API can also add one from the
  current period. `reset_carry` makes the carry into that period zero.
  For a `custom` budget there is no next period: editing the amount
  replaces its single entry.
- `category_id`, `period` and `start`/`end` cannot change after creation
  (every `from` in `amounts` depends on them): PATCH refuses them with a
  Problem code, and the interface says to archive or delete the budget and
  create a new one.
- `carry` — boolean, carry-over on or off. Meaningless for `custom`.
- `archived_at` — optional; an archived budget stops at the period before
  it was archived and keeps its history for past months. A `custom` one
  has a single period: archived before its end, it leaves the figures and
  only its own history shows it (issue #249).

### Spent

`spent(period)` = minus the net of the transactions that
`report.Data.counter()` counts as income or expense, dated in the period,
whose category is the budget's category or one of its subcategories.
Refunds therefore lower it, exactly as on Categorie and Resoconti;
management costs and investment flows are not expenses there and are not
here either. Spent can be negative when refunds exceed expenses in a
period; it is shown as it is.

### Carry-over

For a repeating budget with `carry` on, walking periods from `start`:

```
available(p) = amount(p) + carry_in(p)
carry_in(first period) = 0
carry_in(p) = 0                              if reset_carry at p
            = available(p-1) - spent(p-1)    otherwise
```

Both directions carry: 60 € left in October makes November 460 € on a
400 € budget; 30 € overspent makes it 370 €. With `carry` off,
`carry_in` is always 0. Turning `carry` on or off applies to the whole
history (it is a property of the budget, not of a period).

### Pace and status

For the period containing today:

- `elapsed` = days from the period start to today inclusive, over the
  days of the period.
- `upcoming` = the amounts of the occurrences of active expense series in
  the budget's category tree, due in the period and not posted or
  skipped: those due after today (Ricorrenze's "upcoming"), and those
  already due but still waiting (`pending`, or due today and not posted
  by the scheduler yet). Money that is certainly going out counts, so
  the first days of a period do not look fast or slow because of when
  the scheduler ran.
- `projected` = `recurring_in_period` + (`spent` − `recurring_posted`) /
  `elapsed`, where `recurring_posted` is the part of `spent` that comes
  from posted occurrences in the period and `recurring_in_period` is
  `recurring_posted + upcoming`. Recurring payments are not extrapolated:
  a subscription paid on the 2nd does not make the month look fast.
- `status`:
  - `over` — `spent` > `available`;
  - `above_pace` — otherwise, `projected` > `available`;
  - `on_track` — otherwise.

Past periods have `status` `closed` with their final spent and left;
future periods are not shown.

### Events

An event belongs to one user. Fields: `name`, `amount` (total budget,
cents), optional `start` and `end` (a reminder only; they never filter
transactions), `icon`, `color`, `archived_at`.

`transactions.event_id` — nullable, at most one event per transaction.
Only transactions that `counter()` counts as income or expense can have
one: not transfer legs, not transactions of investment accounts, not
management costs. Income is allowed on purpose: a friend paying back
their share of the holiday lowers the event's spent. A share owed back
(issue #200) does it by itself: its refund goes in the expense's event and
follows it (issue #250). An event's
`spent` is minus the sum of its transactions' amounts, refunds included
(a refund added to the event lowers it). Breakdown by top category, net,
sorted by size. Event state for display: `upcoming` (start after today),
`ongoing` (no end, or end on or after today) or `ended`; `over` when
spent > amount.

Cashback stays out of events (maintainer's decision): it is an extra,
not a refund of the expense. A cashback transaction can never have an
`event_id` (it is read-only on its own anyway), and an event's spent is
what was paid. Category budgets are unaffected: Cashback is a system
category with no budget, and the expense counts in full in its own
category as everywhere else.

Deleting an event clears `event_id` on its transactions; it never
deletes transactions.

### Effects on what exists

- Deleting a category with a budget deletes the budget (the confirmation
  dialog says so); deleting a parent deletes its subcategories and so
  their budgets. Deleting with `move_to` moves the transactions, not the
  budget: the target keeps its own.
- Export and import include budgets, their amounts, events and
  `event_id` (exportdoc gains fields with `omitempty`, so older exports
  still import).
- Deleting a user cascades as for every other table.
- No existing report changes.

## API

All under the existing prefix, `Data` access (sessions and tokens), in
`openapi.yaml`, with Problem error codes listed there.

- `GET /budgets` — the definitions (`?archived=true` adds the archived).
  `POST /budgets`, `PATCH /budgets/{id}` (`carry`, `archived`; `amounts`
  replaced as a whole list), `DELETE /budgets/{id}`.
- `GET /reports/budgets?month=YYYY-MM` — for each budget active in that
  month: the period that contains the month (a quarter, a year, or the
  custom dates overlapping the month), `amount`, `carry_in`, `available`,
  `spent`, `left`, and for the current period `elapsed_bp`, `upcoming`
  (total and the list: date, description, amount), `projected`,
  `status`. Without `month`, the current month.
- `GET /events` (with `spent` and state; `?archived=true` for the
  archived ones), `POST /events`, `GET /events/{id}` (with the breakdown
  by category), `PATCH /events/{id}`, `DELETE /events/{id}`.
- `POST /events/{id}/transactions` with `{"ids": [...]}` — add several
  transactions at once; a transaction already in another event moves.
- Transactions: `event_id` in the body of create and patch (`null`
  removes it), in every transaction returned, and `?event=<id>` as a
  filter of `GET /transactions`.

## Interface

Desktop, frame 36:

- **Budget** in the sidebar between Ricorrenze and Resoconti, with the
  number of budgets over in red when there are any.
- Header: month selector (‹ Dicembre 2026 ›) and "Nuovo budget".
- Strip: day N of M and days left, counts of on track / above pace /
  over.
- "Per categoria": one row per budget — icon and name, period tag,
  carry-over tag (+/− with the month it comes from), bar with the spent
  part (black on track, amber above pace, red and hatched beyond 100%),
  hatched grey for upcoming recurring, a vertical mark at today's
  position; caption (percentage and status, the end-of-period estimate
  when above pace, the next recurring payment); spent of available and
  left (or "oltre di").
- Clicking a row opens Movimenti filtered on that category and period;
  a pencil or the row's menu edits the budget.
- "Eventi" column: each event with icon, name, dates and state, count of
  transactions, a bar split by category, spent of total and left;
  "Nuovo evento" at the end. Ended events hidden behind "mostra anche i
  conclusi". Clicking opens the event page.

Event page (frame 38, left): header with Modifica and "Aggiungi
movimenti"; budget, spent, left; split bar and category table; the
event's transactions with a × that removes a transaction from the event
(not deleting it). "Aggiungi movimenti" opens a picker of transactions
(search, date range, checkboxes) that posts to
`/events/{id}/transactions`.

Dialogs (frame 38): "Nuovo budget" with Per categoria / Evento; for a
category: category (searchable, `CategoryInput`), period (Mensile,
Trimestrale, Annuale, Date scelte), amount, from month, carry-over
switch, note on what counts. For an event: name, total, optional from
and to.

Editing (frame 40): "Modifica budget" is the same dialog, prefilled, with
category and period read-only; the amount applies from next month
("Da gennaio 2027: 450,00 €"); an "Azzera il riporto" action (sets
`reset_carry` on the next period, or on the current one if chosen);
Archivia and Elimina in the footer. Archived budgets appear under
"mostra anche gli archiviati", greyed, with "Riattiva". "Modifica
evento" is the event dialog prefilled, with Archivia and Elimina.

Transactions: the transaction panel gains an optional "Evento" field
(only active events, plus the current one if archived). Movimenti gains
multi-selection with a bar "N selezionati · Aggiungi a evento ▾" (new:
Movimenti has no selection today).

Phone, frame 39: Budget is reached from "Altro". Same content in one
column: strip, rows with the figures above the bar, events below; the
event page as its own screen with back button.

Hidden amounts (the eye button) blur every figure on these pages, like
elsewhere.

## Author's calls

- One live budget per category; parent and subcategory budgets are
  independent and both count a subcategory's spending.
- System categories cannot have a budget; any other category can.
- Category, period and dates are fixed once created.
- Waiting and due-today occurrences count as upcoming in the pace.
- Events accept only counted transactions, income included.
- "Azzera il riporto" is in the edit dialog, not only in the API.
- Spent is not floored at zero.
- Amount changes from the interface apply from the next period; the
  first period's amount is the one entered at creation.
- `carry` is a property of the whole budget, applied to its full
  history.
- Event dates are a reminder only.
- A transaction moves when added to a second event, without asking.
- Transfer legs cannot join an event.
- The pace formula above (recurring payments not extrapolated).
- Archiving rather than deleting keeps past months readable; deleting is
  also possible and removes the history.

## Left to the builder

- Table and column names, migration `0009_…`, indexes.
- How the walk over periods is coded (it lives in the `report` package,
  pure, fed by `report.Data` extended with budgets, events and the
  occurrences it needs).
- The exact picker UI for "Aggiungi movimenti" within the existing look.
- Dark mode and phone details following the existing pages.
- Splitting the work into issues and commits (one logical change each).
