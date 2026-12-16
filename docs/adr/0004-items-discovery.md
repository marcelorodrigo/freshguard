# ADR 0004 — One row at every width for inventory discovery

- **Status:** accepted. The screen lands with the first redesigned Items implementation, and this document is what that implementation is held to; the numbers it quotes are the prototypes' measurements.
- **Date:** 2026-12-05
- **Baseline:** three Items presentations prototyped for [#610](https://github.com/marcelorodrigo/freshguard/issues/610) on the tokens of [ADR 0002](0002-visual-identity.md) and the shell of [ADR 0003](0003-navigation-and-home.md) — the screen that ships, a compact-cards-plus-wide-table variant, and one row at every width — judged against [`docs/ux-criteria.md`](../ux-criteria.md).

## Context

Items is the discovery question: *what do we have?* Today at `/items` it is **one table at every width**, with a "Columns" menu of five toggles, a sortable header per column, a checkbox on every row (and one in the header), Previous/Next, and no filter of any kind.

The API behind it is a keyset page: `GET /api/items?q=&sort=&limit=&cursor=`. `q` matches name, description, barcode and tag names as a substring; `sort` is a comma list over `name`, `quantity`, `earliest_expiration`, `created_at`, `updated_at`; the cursor names the sort and the filter, so it stops being usable the moment either changes; there is **no total** and no count of any kind. The list resource carries ten fields — `id`, name, barcode, description, tags, the computed quantity and earliest expiration, the batch count and two timestamps.

Three inputs fixed the shape of the question:

- [#605](https://github.com/marcelorodrigo/freshguard/issues/605) separated expiry attention, Item discovery and Batch action, and recommended *adaptive mobile rows and wide comparison views* — not a table with columns hidden at narrow widths.
- [ADR 0003](0003-navigation-and-home.md) made Items the second of three destinations and handed four things here: rows versus table, the collection state in the URL (it is component state today), the **location filter gap** — without it "Locations → Items of that location" (scenario 4 of §10) dead-ends — and the Android digest's `items?sort=earliest_expiration&dir=asc` link, which the SPA ignores and which carries a `dir` parameter the API now refuses.
- [`docs/ux-criteria.md`](../ux-criteria.md) made the answer countable: the six widths of §3 each in portrait and landscape, 44 px targets with a 24 px floor, no horizontal page scroll, the screen's primary action inside 8 Tab presses from load where the shell already spends seven, and the four states of §7 — loading, empty, error and, because this screen has a search and filters, no-results.

The freeze list is not in question: this is an **Item** list. Filtering it by a location or a tag is still not a batch collection, and no Batch is browsable outside its Item or an attention surface.

Three renders were built on one stylesheet, one data set and one shell — same copy, same tokens, same states:

- **current** — the screen that ships, inside the ADR 0003 shell so the shell is not the variable: one table, the column chooser, a checkbox per row.
- **table** — compact cards below 768 px, a `<table>` from 768 px whose tags and batch-count columns are hidden until 1024 px.
- **rows** — one row component at every width, aligned into columns from 1024 px, no field ever hidden, selection behind a mode.

## Decision

1. **Items is a list of rows at every width. There is no table on the screen.** One row shows six things and only six: the Item's name, its tags (summarized on the row as a count so a long tag list cannot stretch the row), its computed quantity, its **first batch expiry with its state word and the ADR 0002 mark**, its batch count, and its own Delete. The same six appear at 320 px and at 1440 px. From 1024 px the row is laid out as aligned columns under a static header row — name + tag count, quantity, first expiry, batch count, actions — at 58 px; below it the row wraps to compact lines. Alignment is the wide treatment; it is not a second layout with a smaller set of fields.

2. **An Item with no batches is drawn, not omitted.** Its quantity is `0`, its expiry cell says **No stock** with the neutral mark and no date, and its batch count is `0`. The API sorts an Item with no earliest expiration last in both directions (`docs/api.md`), so under the expiry sort those rows collect at the end — a property the screen states rather than hides.

3. **A row is two controls, not four.** The name is the link to the Item — which *is* the edit form — so the separate **Edit** button goes; the other control is **Delete**, and it is never the row's default action. The row's Delete confirms against the Item and its batches by name, with the dialog the batch screen already uses.

4. **Selection is a mode, entered from the toolbar.** *Select* turns the rows into checkboxes, turns the toolbar's mode button into **Cancel**, and shows a bar above the rows reading **"N selected · Delete · Cancel"**; leaving the mode, changing the page, the search, the sort or a filter clears the selection. The bar is a `role="status"` region, so the count is announced without stealing focus. A per-row checkbox that is always on screen is rejected: it costs ten tab stops per page, it is silently armed while a thumb scrolls, and it puts Delete one mis-tap from a list.

5. **Sort is one control at every width — a native `<select>` — offering the six orders a household uses: name A–Z and Z–A, first batch expiry earliest and latest, quantity most and least.** `created_at` and `updated_at` stay API sort keys and are not offered, and description and barcode are **search inputs, not columns**: the five-toggle column chooser is gone. Six options in one control rather than a key plus a direction toggle, because ascending-only would make `-quantity` unreachable, and rather than header buttons, which cannot exist at 320 px where the table's headers are inside a horizontal scroller.

6. **Search stays the collection's filter; Items does not adopt tiered search.** `q` is the substring match the endpoint documents, applied server-side, and the order is the sort's. Tiering is a *rank* — barcode exact, barcode prefix, name prefix, description prefix, then substring — and it exists to answer *find this one thing now*, which is Quick Consume's job over `/api/search`. A rank on Items would have to become both a sort key and a cursor key, and a discovery screen ordered by relevance would fight every other order on it. Quick Consume keeps its tiers untouched.

7. **Search is always visible; the sort and the two filters sit behind one disclosure below 1024 px.** Below that width the toolbar is *search · Filters (n) · Select*, and the applied filters are removable chips — the chips are the whole representation of filter state there, and they stay visible when a filter matches nothing. From 1024 px the sort, the location and the tag selects are inline and the chips disappear. A disclosure is not a hidden *field*: every field of every row stays on the row at every width, which is the difference this decision turns on.

8. **Two filters, both exact: a location and a tag.** `q` is a substring over four fields, so it cannot say *tagged dairy* — it would also return an Item called "Dairy milk" that carries no such tag — and it cannot say *in the Fridge* at all, which is the second half of scenario 4. Both compose with `q` and with each other, and both are drawn from endpoints that already exist: `GET /api/locations` for the id, `GET /api/tags` for the name. Tags stay displayed on the row as a count and searchable through `q` as well: the filter narrows, it does not replace what the row says. A filter naming a location or a tag that has since gone answers **an empty page with the chip still visible and removable**, never a rule violation and never a dead screen: it is a view, and a stale bookmark must be able to say what it asked for and offer to stop asking.

9. **The collection lives in the URL: `/items?q=&sort=&cursor=&location=&tag=`.** `q`, `sort`, `location` and `tag` are written with `router.replace` (a keystroke is not a history entry), paging and the selection mode with `push`. A change to the search, the sort or either filter drops the cursor, exactly as the API demands. A cursor the API refuses — one built for another sort or another filter, or one that does not decode — is **never an error screen**: the request answers `422 cursor: invalid`, and the screen drops the cursor, reads the first page and says so inline ("That page is no longer available"). An unknown `sort` key falls back to `name` rather than being forwarded, and the screen never renders a count, because the API has none.

10. **The Android digest link is read, normalized and never forwarded.** `items?sort=earliest_expiration&dir=asc` keeps working: the screen reads `sort` and `dir` from its own URL, folds `dir=asc|desc` into the sort key's sign, rewrites the address to the canonical spelling (`?sort=earliest_expiration`) and sends only `sort` to the API, which refuses `dir`. The Kotlin constant is untouched; the link simply starts meaning what it says.

11. **The four states are the screen's, not the list's.** *Loading*: neutral skeleton rows and a status line, with the actions available. *Empty*: "No items yet", one sentence, Add item — no error styling. *No results*: the term and the filters named, with **Clear filters** and the search still in reach. *Error*: an inline alert with Retry **and the search and filters still usable**, because a failed read is not an empty inventory. Nothing in these states moves: the skeleton holds the row geometry, the chips and the disclosure fade only if a transition is added at all, and any such transition carries `motion-safe:` and carries no meaning (§5).

12. **A selection is deleted one `DELETE` per row — there is no bulk endpoint, and this decision adds none.** The confirm names how many Items and that their batches go with them; the selection is the page's ten rows, never "all matching", which the API cannot express without a total; and a row that refuses is reported by name while the rows that went stay gone, the rule the API and the screen already share.

13. **The wide alignment is drawn, not tabular, and the row stays a list.** The markup is a `<ul>` of `<li>`, each Item's name is the link and therefore the row's accessible name, and quantity, batch count and expiry keep a visually-hidden label at every width, so nothing depends on a drawn header row or on a column position read out of a table that no longer exists. The header row from 1024 px is decorative and `aria-hidden`. The row itself is not a control: its name link activates with Enter and its Delete button with Enter and Space, and both are in the tab order in that order. The mode, the disclosure and the chips are ordinary buttons carrying their state in `aria-pressed` or `aria-expanded`.

14. **The budget is met where it is measurable.** Add item — the screen's primary action per ADR 0003 — is the **8th** Tab stop from load at every width, Find & consume the 9th, the search field the 10th. Every control is ≥ 44 px, including the row's name link, which the shipped table renders at 21 px.

## What the prototypes measured

Every page was rendered at **320×800, 360×800, 390×844, 568×320, 640×360, 768×1024, 844×390, 1024×768 and 1440×900** — the widths of §3, each in the orientation its role is drawn in — and at **360×800 and 1440×900** in the other three scheme/locale combinations, from one generated page set per model and locale: **360 screenshots**. The measurement pass covers the same pages in both locales — 144 renders in `en` and 216 in `pt-BR`, one per page and width — **360 measured renders** in total. Measurement and screenshots both came from Chrome's DevTools Protocol, so layout, focus order and the images came from one engine.

### The row, at the widths of §3

| Check | current | table | rows |
| --- | --- | --- | --- |
| Fields inside the viewport at 320 / 360 / 390 px | quantity, expiry | all six | all six |
| … at 768 px | quantity, expiry, tags — **the actions are behind the scroller** | name, quantity, expiry, actions — **tags and batches are hidden** | all six |
| … at 1024 and 1440 px | all six | all six | all six |
| Container scroll, `en` (320 / 360 / 390 / 768) | 240 / 200 / 170 / 40 px | none | none |
| Container scroll, `pt-BR` (320 / 360 / 390 / 768) | 301 / 261 / 231 / 101 px | none | none |
| Row height (320 / 390 / 768 / 1440) | 61 px | 135 / 135 / 65 / 65 px | 135 / 112 / 89 / 58 px |
| Controls in a row | 4 | 2 below 768, 4 above | 2 |
| Focusable stops on the page (320 / 1440) | 56 / 56 | 33 / 58 | 33 / 35 |
| Targets under 44 px | 10, at every width | 0 | 0 |
| Targets under the 24 px floor | 3 at ≤ 768, **10 at 1024+** | 0 | 0 |

The table does not overflow the page at any width — its container scrolls, which §3 allows and nothing announces. What it costs is the two things the ticket names: at 320 px the tags and **the row's actions** are 240 px off-screen (301 px in `pt-BR`), and from 768 px a table has to *drop* columns to fit. The row component hides nothing and scrolls nothing at any width.

The target row is one number per page, and it is the ten name links: seven of them wrap to two lines at narrow widths, which puts them between 32 and 37 px — above the floor, still under this project's 44 — and at 1024 px and above all ten sit at 21 px, under WCAG 2.5.8's floor as well. That is what a table cell does to a link that is the whole content of the cell.

### Tab stops from load, `en`

| Control | current | table | rows |
| --- | --- | --- | --- |
| Add item (the screen's primary action) | 8 | 8 | 8 |
| Find & consume | 9 | 9 | 9 |
| Search field | 10 | 10 | 10 |
| Sort | 13 at every width — a header inside the scroller | 11 below 768 (a select), 13 at 768–1023, 15 from 1024 (a header, the select still at 11) | 11 from 1024; behind the disclosure below it |
| Location filter | — (none exists) | behind the disclosure below 1024, 12 above it | behind the disclosure below 1024, 12 above it |
| The first row's open | 17 | 13 below 768, 17 at 768–1023, 19 above | 13 below 1024, 15 above |
| The first row's Delete | 19 | 14 below 768, 19 at 768–1023, 21 above | 14 below 1024, 16 above |
| Bulk delete, once a selection exists | 11 | 13 below 768, 12 at 768–1023, 14 above | 13 below 1024, 15 above |
| Previous / Next | 56 | 33 below 768, 56 at 768–1023, 58 above | 33 below 1024, 35 above |

Four controls per row is the keyboard cost of the table. It is why the shipped screen carries 56 focusable stops where the row carries 35, and why its pager is 21 stops further away. The three tie on everything before the first row, which is where ADR 0003's budget lives — `main` starts after the shell's seven stops, so the screen's own actions begin at the 8th. Two numbers need their footnote: the bulk button exists only once a selection does, so its stop is the toolbar position it takes *after* a row is ticked; and the table's two sort stops are the duplication this decision removes — a select and a header for one piece of state, chosen by width.

### Taps, one tap being one activation

| Action | current | table | rows |
| --- | --- | --- | --- |
| Open an Item | 1 | 1 | 1 |
| Delete one Item (action + confirm) | 2, the action being behind a horizontal scroll below 1024 px | 2 | 2 |
| Delete two Items | 4 | 4 | **5** — the mode is one deliberate tap |
| Sort by first batch expiry | 1 (a header inside the scroller) | 1 below 768, 1 above | 2 below 1024, 1 above |
| Filter to one location | impossible | 2 | 2 |
| Next page | 1 | 1 | 1 |
| Scenario 4: Locations → Items of a location | impossible | 1 | 1 |

The row costs one tap on the bulk path and one on the filter path at phone widths, and pays both back in tab stops and in not arming a destructive selection while somebody scrolls. It is the only model in which *sort*, *filter* and *act on a row* are all reachable without scrolling a container sideways.

### What the prototypes changed

- **The row lost its Edit button.** The first draft carried Edit beside Delete, the way the shipped table does; the Item screen is the edit form, so it was a second control for one destination — a tab stop per row for nothing.
- **The filters became a disclosure below 1024 px.** Inline, the three selects push the first row 130 px down at 320 px and the labels wrap to two lines; behind one button the toolbar is three stops and the applied filters are chips. The fields themselves never move into the disclosure.
- **The sort left the header.** With the header inside the table model's scroller at 320 px, and the compact card view having no header at all, the table variant needs a *second* sort control below 768 px. One select at every width is what removed it.
- **The selection left the row.** A checkbox on every row read as harmless until the stop count: ten rows meant twenty extra stops and an armed Delete.
- **The sort select grew its descending forms.** The prototypes offered three keys with no direction control, which left `-quantity` unreachable; the decision offers six orders in the one control, so the stop counts above stand and the capability does not go missing.

## Rejected

| Option | Why not |
| --- | --- |
| The table at every width (today's screen) | At 320 px it puts the tags and the row's actions 240 px off-screen (301 px in `pt-BR`) behind a container scroll nothing announces, and its cell links are 21 px — under WCAG's 24 px floor, let alone the project's 44, and four controls per row double the keyboard cost. |
| Compact cards below 768 px, a table from 768 px | From 768 to 1023 px the table must hide tags and the batch count to fit — the "shrink and hide" this ticket exists to avoid — and its compact view cannot sort, so the same state grows a second control. |
| The table only from 1024 px, rows below | Two markups for one screen, and each width band gets a different focus order and a different row. At 1440 px it shows exactly what the row shows, with four controls per row instead of two, and its only advantage — header sorting — is one select. |
| An always-visible checkbox per row | Twenty extra tab stops per page, an armed destructive selection under a thumb, and Delete one tap from a scroll gesture. The confirm dialog is unchanged either way. |
| Filtering by tag through `q` alone | `q` is a substring over name, description, barcode and tag names, so *dairy* returns an Item called "Dairy milk" that has no such tag — a filter that answers a question nobody asked. The filter is exact and composes with `q`; no second way of spelling it is offered. |
| Tiered search on Items | A rank is a fifth order over the same rows, and it would have to become a sort key and a cursor key to page honestly. Ranking belongs to Quick Consume's *find one thing now*; discovery is ordered by what the household asked for. |
| A location filter matching the location's descendants | The Locations screen's `batch_count` is the location's own batches and its delete rule is "holds batches" — a subtree filter would make the number, the list and the refusal disagree unless the count became recursive too. Exact match keeps all three honest, and a parent with no own batches simply offers no link. |
| Keeping the column chooser | Five stateful toggles for columns that hold single values nobody compares; the tab cost is a menu plus five checkboxes, and the state was never in the URL. |
| Rewriting the URL on every keystroke | Back would walk through the search; the four filter parameters replace, pages push. |
| Dropping the cursor from the URL | Back, Forward and a copied address would all lose the page. A stale cursor is answered by a notice and the first page, not by hiding the state. |
| Reshaping the numbers when a location filters the list | The Item resource is a total by construction; a per-location quantity would be a second aggregation, a different number under the same label, and a new set of cursor keys. The caption says *Items with stock in Fridge* and the row keeps saying 4. |
| Requiring a filter to name something that exists | A view is not a write: a bookmark whose location was deleted should say what it asked for and offer to clear it, not refuse to render. The empty page plus the chip is the honest answer for both filters. |
| A last-page jump, page numbers or an item count | The API answers no total — the deviation table in `REWRITE.md` records why — and a keyset cursor names a row, not a position. |

## The API prerequisites

Two changes, both named here rather than smuggled into a screen, and neither made in a prototyping ticket:

1. **`GET /api/items?location=<id>&tag=<name>`** — `location` is exactly that location (an Item with at least one Batch there); `tag` is an exact, case-insensitive name. An unknown value in either is an **empty page**, not a rule violation: both are views, and a stale one still has to render and say what it asked for. Both compose with `q` and `sort`, both answer the page object unchanged, and the rows keep the Item's totals — a filtered list is "items with stock there", not "stock there". The Locations screen offers its link only on a location whose `batch_count` is above zero, so the number on the row is the stock the link opens.
2. **The collection filter travels with the page.** The pagination query gains the two filters, the `Request` and the `Cursor` carry them beside the search term, the page echo and the links repeat them, and a cursor built for another sort or filter is refused with the same `422` that guards the search term today. Without this, a page 2 asked for with a location filter would resume at a cursor that named a different collection.

`docs/api.md`, `docs/openapi.yaml` and the pagination tests change with them, in the pull request that implements the screen, which is also where the deviation rows in `REWRITE.md` are written — as ADR 0003's Items row was. The `recently-expired` ordering and `/api/items`' other parameters are untouched.

## Consequences

- `ItemsListView` becomes a row list: the collection module gains the two filters and URL binding, and `api.ts`'s `ItemFilters` gains `location` and `tag`. `createCollection` keeps its one job — the page, the cursors, the debounce — and gains a seam for a query rather than a router import.
- The column chooser, the sortable table headers and the per-row Edit button are deleted; the five column-chooser strings (`common.columns`, `common.description`, `common.barcode`, `common.created`, `common.updated`) lose their only screen, and the two locales drop them in the same pull request.
- `README.md`'s screen table is unchanged — same route, same screen — and the deviation table gains the rows this decision changes when the screen lands.
- [#611](https://github.com/marcelorodrigo/freshguard/issues/611) inherits the confirm dialog's wording rules (count, batches, no undo) and the rule that a failed row in a selection is named while the rest stay gone; [#612](https://github.com/marcelorodrigo/freshguard/issues/612) inherits the row, the checkbox, the mode button and the disclosure as shared controls; [#613](https://github.com/marcelorodrigo/freshguard/issues/613) inherits Locations' **View items** link and its condition.
- [#614](https://github.com/marcelorodrigo/freshguard/issues/614) inherits one delivery question this document does not answer: whether the two API prerequisites and the screen land in one pull request or two.
- The Android shell is untouched: the same origin, the same WebView routes, and the digest link now opens a list sorted by first-batch expiry.
- No dependency, no bundle-size and no memory consequence: no endpoint is added and no library is taken on.

## Evidence

The three models were generated from one script on one stylesheet and rendered through Chrome's DevTools Protocol for both measurement and screenshots. The prototypes are decision aids and are not committed: what survives is this document. Its stop counts are reproducible from the composition it fixes — six fields on a row, two controls in it, one sort control, one disclosure, and the shell's seven focusable stops before `main` — while its pixel figures are the prototypes' own and are not, since the stylesheet they came from is not kept. As §11 says, the gates are what the implementation is held to: the axe sweep, the declared pair list and the motion sweep, none of which a prototype owes. §8's pseudo-locale was likewise not generated here; `pt-BR` at 320 px stands in for the width half of it, and the implementing pull request runs the real thing.
