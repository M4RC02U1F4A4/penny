# «Profondità»: a richer look for the whole app

Canvas frames 60B (desktop, light), «60B · Profondità — telefono, chiaro» and
«60B · Profondità — telefono, scuro (prima schermata)»; A and C were drawn and
set aside. Issue: see the commit that closes it.

## Why

The maintainer finds the current look (D3, issue #171) "too simple". D3 is
flat: blocks of solid colour, no shadows (`--sh: none`), lines and bars with
no texture, numbers without context. The new look keeps everything D3 got
right (layout, sidebar, Bricolage + Inter, palette A, the five accent
colours, the logo) and adds depth and detail on top.

## Goals

- **Everywhere** (shared CSS, every page changes together):
  - layered soft shadows on cards and tiles instead of none; in dark, a thin
    light ring plus a deep shadow;
  - the page ground carries two faint glows of the accent colour;
  - the sidebar: a vertical gradient, a faint accent glow at the top, the
    active item on a gradient with a short accent bar on its left edge;
  - the dark hero block (net worth, investments): a gradient, a large
    accent glow in the top-right corner, a fine grain;
  - buttons: the dark ones get a gradient and an inner highlight; the
    primary action («Nuovo movimento») is filled with the accent colour;
  - the phone bottom bar: a gradient, the active tab with a soft glow, the
    + on a lilac gradient.
- **Panoramica** gains, on top of the shared style:
  - the net worth line drawn with a glow, its area with a gradient; under
    the headline, a bar splitting the net worth into Liquidità and
    Investimenti at the chart's date, with both amounts;
  - each of the three month tiles gets a small chart of the last 6 months:
    bars for income, a line for expenses, a ring for the share put aside;
  - the expenses card: the ring's segments separated by a gap; under it a
    box Speso / Rimborsato / Netto; in the table, a 6-month line per
    category (desktop only) and the change as a coloured pill;
  - the next recurring payments show their date as a small calendar leaf;
  - the latest movements are grouped by day, each day with its total.

## Non-goals

- No new data on the server: everything comes from endpoints that exist
  (`/reports/summary?by=month`, `/reports/net-worth` with `accounts`,
  `/reports/categories?by=month`).
- The other pages keep their layout; they only get the shared style. Each
  one is enriched later, drawn first.
- The overview budget card keeps its behaviour (counts, then only the
  budgets that need attention); it only gets the new card style. The
  mockup's row of all five budgets is not part of this change.
- No dashed investments line in the net worth chart (the mockup had one;
  it would need a series per account kind).

## Anti-goals

- Gradients and glows that fight the numbers: amounts stay the most
  contrasted thing on every card.
- A look tied to violet: every glow, bar and highlight follows the accent
  colour (`--violet`, `--lav`), so blue, teal, pink and graphite work.
- Anything loaded from outside: the grain is an inline SVG as a `data:`
  URL (allowed by `img-src 'self' data:`).

## Constraints

- Light and dark, desktop and phone, the five accent colours.
- Hidden amounts (the eye) still hide every number, including the new
  small charts' labels; the charts themselves may stay.
- Money in integer cents; no new dependency.

## Approaches considered

- **A · Strumento di precisione**: thin borders, Geist and Geist Mono, dense
  tables. Serious, but cold and far from D3. Set aside.
- **B · Profondità**: D3 with richer surfaces and small charts. **Chosen**
  ("60B mi piace molto"), applied to the whole app's shared style plus the
  Panoramica's own additions (maintainer's choice "1").
- **C · Rapporto finanziario**: serif type, hairlines, a sentence summing up
  the month. Elegant but still "simple", and it needs a new summary
  feature. Set aside.

## Left to the builder

- Exact shadow values and glow sizes, as long as the frames are matched.
- Where the 6 months end: the period's last month (for a year, its last
  six months).
- The tile charts' exact geometry.
