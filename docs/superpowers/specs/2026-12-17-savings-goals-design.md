# Savings goals — design

Canvas frames «79A · L'obiettivo segue i conti» and «79B · Salvadanai
dentro un conto». The maintainer asked for both, living together in one
list of goals, with this rule: a goal can follow the balance of some
accounts, or be a pot inside one account that money is put into and taken
out of by hand; an account with pots counts, for a goal that follows it,
only the part not put in its pots.

## Why

Budgets say how much may go out; nothing in Penny says what the money
left is for. A goal gives a target (and maybe a date) to money put aside:
an emergency fund, a holiday, a car.

## Goals, non-goals, anti-goals

- Goals: one list of goals in Budget; a goal of either kind; progress,
  what is missing, and, with a date, whether the pace is enough; pots on
  their account's page with «Metti» and «Togli».
- Non-goals: a series that puts money in a pot by itself; goals shared
  between users; goals in the reports.
- Anti-goals: the same euro counted by two goals; a pot that changes an
  account's balance, a report or a budget. Putting money in a pot is not
  a movement.

## Approaches

1. **Two kinds of one goal** (chosen, the maintainer's rule): kind
   `accounts` (79A) or `pot` (79B), one table, one list, one dialog with
   a switch.
2. Two separate features (goals in Budget, pots in accounts). Rejected:
   two lists of what money is for, and the double count between them is
   harder to see.

## Data

Migration `0023_goals.sql`:

- `goals`: `id`, `user_id`, `name`, `target` (cents, > 0), `due` (a
  date, the last day of the month picked; null without one), `icon`,
  `color`, `kind` (`accounts` | `pot`), `account_id` (the pot's account;
  null for `accounts`), `since` (`accounts` only: count what the accounts
  gained from that day; null counts their whole balance), `archived_on`,
  `created_at`, `updated_at`.
- `goal_accounts`: `goal_id`, `account_id`, `user_id`, the accounts an
  `accounts` goal follows (at least one).
- `goal_moves`: `id`, `user_id`, `goal_id`, `date`, `amount` (cents,
  not 0: positive puts money in the pot, negative takes it out), `created_at`.

Rules:

- An account is followed by at most one goal of kind `accounts` that is
  not archived (409 `account_taken`).
- A pot's account is a cash account; a followed account may be either kind.
- Taking out more than the pot holds on that day is refused
  (422 `amount`, `more_than_saved`).
- An account with goals cannot be deleted (`account_in_use`, as for
  series); archiving it leaves its goals alone.
- Deleting a goal deletes its moves. Archiving it («fatto») takes it out
  of the list; an archived pot no longer holds money aside.
- The backup document carries goals, their accounts and their moves,
  left out when empty like events.

## Figures

Pure functions in `report` over the report data plus the goals.

- An account's **set aside** on a day: the moves up to that day of its
  pots not archived. Its **free** part: its value on that day minus set
  aside. Free can go below 0; the account page says so.
- **Saved**:
  - pot: its moves up to today;
  - accounts: the sum of free over its accounts today, minus the same
    sum at the end of the day before `since` when there is one.
- **Pace**: what saved grew in the last three months, divided by 3;
  nothing from before `since` counts (issue #251).
- With `due` and saved below the target:
  - **needed**: what is missing, divided by the months left (at least 1);
  - **expected**: the share of the time gone from the start to the due
    date. The start is `since` for an `accounts` goal, the first move for
    a pot, and the creation day otherwise.
- **Status**:
  - `reached` when saved ≥ target;
  - with a date: `on_track` when the pace is at least the need, `behind`
    otherwise;
  - without a date: `open`.

## API

- `GET /goals?archived=&account=`: goals with their figures; `account`
  keeps the pots of that account.
- `POST /goals`, `GET`, `PATCH`, `DELETE /goals/{id}`: the input is `name`,
  `target`, `due`, `icon`, `color`, `kind`, plus `account_ids` and `since`
  (accounts) or `account_id` (pot), and `archived`. The kind does not change.
- `GET`, `POST /goals/{id}/moves` and `DELETE /goal-moves/{id}`: moves
  of a pot, newest first; a goal of kind `accounts` has none (409
  `not_a_pot`).
- The account page takes its pots from `GET /goals?account=`: the free
  part is the balance minus what they hold.

## Interface

- **Budget**: a card «Obiettivi» under the events, as frame 79A. Each goal
  shows:
  - its icon and name, and where it lives: the account names, «dal 1/10» or
    «salvadanaio in Conto risparmio», with «entro agosto 2027»;
  - saved of target, the bar with the line of today when there is a date;
  - the status line («in linea · 400 €/mese, ne servono 350», «indietro
    …», «raggiunto»), and what is missing.
  «+ Nuovo obiettivo» opens the dialog. A goal opens it to edit, with
  «Segna come fatto» and «Elimina». «Conclusi» shows the archived ones.
- **Dialog**: name, amount, «Entro» (a month, optional), icon and colour
  as events have them, then «Dove sono i soldi»:
  - «Segue dei conti»: the cash and investment accounts with their free
    part, a ticked one taken by another goal greyed with its name;
    «Cosa conta»: all the balance, or only what comes in from a day;
  - «Salvadanaio in un conto»: one cash account.
- **Account page** (cash accounts with pots, or after «+ Nuovo
  obiettivo» there):
  - the hero shows the split bar of the balance: pots and «Libero»;
  - a card «Messo da parte» lists the pots with «Metti» and «Togli» and
    the free part, red when below 0.
- **Metti / Togli**: a small dialog with the pot, the amount, the day,
  and «Libero su Conto risparmio: 800,00» under the amount.
- Words in all five dictionaries; hidden amounts blur like elsewhere.
- Goal icons come from the icon set accounts use (piggy-bank by default),
  colours from the shared palette.

## Calls made without the maintainer

- `due` is a month, stored as its last day, as the mockup's «entro
  agosto 2027».
- Pace over three months, as frame 79A says.
- An archived pot frees its money; an archived `accounts` goal frees its
  accounts for another goal.
- A pot only on cash accounts: an investment's value moves by itself,
  and a pot there would go wrong without anyone touching it.
