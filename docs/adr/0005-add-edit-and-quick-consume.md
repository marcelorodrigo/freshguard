# ADR 0005 — One page per intent for adding, editing and consuming

- **Status:** accepted. The screens land with the first redesigned Item and Quick Consume implementation, and this document is what that implementation is held to; the numbers it quotes are the prototypes' measurements.
- **Date:** 2026-12-05
- **Baseline:** three workflows prototyped for [#611](https://github.com/marcelorodrigo/freshguard/issues/611) on the tokens of [ADR 0002](0002-visual-identity.md) and the shell of [ADR 0003](0003-navigation-and-home.md) — the screens that ship, a three-step wizard, and one page per intent with progressive disclosure — judged against [`docs/ux-criteria.md`](../ux-criteria.md).

## Context

Three screens answer the same daily question — *what changed in the kitchen?* — and each one is a workflow, not a form:

- **Add Item** at `/items/new`: name, barcode, description and tags, then Save. It creates the Item and nothing else. Stock is a second visit: open the saved Item, press **New batch**, pick a location, a date and a quantity, Save.
- **Edit Item** at `/items/:id`: the same four fields plus a read-only total quantity, then a Batches card that puts an inline editor above a table of batches, with a **Columns** menu, a per-row **Edit** and **Delete**, and a confirm dialog for the delete.
- **Quick Consume** at `/quick-consume`: a search box, one card per Item, one table row per batch, a red **Consume** button on each row, and a modal confirm.

The API these screens drive is fixed by `docs/api.md`: an Item carries `name`, `barcode`, `description` and `tags`; stock is a list of batches with `location_id`, `expires_at` and `quantity`; `POST /api/items` accepts no batches, and `POST /api/items/{id}/batches` needs an Item that already exists; a consumption is one unit per `POST /api/batches/{id}/consumptions`, with `409` when the batch went in the meantime; quantity zero is not a state a batch can hold.

Three inputs fixed the shape of the question:

- [#605](https://github.com/marcelorodrigo/freshguard/issues/605) separated attention, discovery and action and asked for interactions that stay honest to the current API.
- [ADR 0004](0004-items-discovery.md) deleted the per-row **Edit** button because the Item screen *is* the edit form, and handed this ticket the confirm dialog's wording rules — count, location, date, no undo — and the rule that a failed row is named while the rest stay gone; it also removed the column chooser from Items, and the batch table still carries one.
- [`docs/ux-criteria.md`](../ux-criteria.md) made the answer countable: nine widths from 320 to 1440 px, 44 px targets with a 24 px floor, no horizontal scrolling, the first content action at the 8th tab stop after the shell's seven, and the states of §7 — loading, empty, error and no-results.

The freeze list is not in question: no consumption history, no bulk consume and no bulk delete. That rules out undo for a consumption and a stepper that would turn one intent into N writes.

Three workflows were built on one stylesheet, one data set, one shell and the same copy:

- **current** — the screens that ship, inside the ADR 0003 shell so the shell is not the variable.
- **wizard** — the same fields split into three steps per intent: *What is it*, *Where and when*, *Details*.
- **onepage** — one page per intent: identity and the first batch together, description and tags behind one disclosure, the batch editor inserted into the batch list, and consume confirmed in the row.

## Decision

1. **Add is one screen and one save.** It reads, in this order: barcode with its scan button, name, description and tags behind one disclosure, then the **first batch** — quantity, location, expiry. Save creates the Item and its first batch in one write once the API prerequisite below lands; the task "I bought milk" is then one screen, one write and one activation, instead of the shipped two screens, two writes and six activations.

2. **The form's actions are sticky at the bottom edge.** Save and Cancel stay in view while the page scrolls, above the shell's bottom bar below 768 px, and the page carries bottom padding so no field can end up permanently under them. Measured, the primary action is zero pixels away at every width and in landscape, where the shipped Edit screen puts it 477 px below the fold.

3. **Every required field is on the page; only optional fields are disclosed.** `name`, `quantity`, `location` and `expires_at` are never behind a control. Description and tags are optional by the schema, so they are the whole of **Description and tags**, one disclosure, the same at 320 px and at 1440 px. A disclosure that hid a required field would make the form unanswerable without first opening a drawer, which is not disclosure but a hidden step.

4. **Edit is the same page, plus the batches.** No second layout, no tabs: the identity card is identical to Add's, and the batch list follows it. The list shows four things per batch — location, expiry with its ADR 0002 state mark, quantity, and Edit/Delete — and **Add batch** inserts the editor *into the list* at the point the new row will be, rather than pushing the list down from above it.

5. **The wizard is rejected.** Three steps cost two more activations, two more screens and one more navigation decision per Item; the measured cost is 37 focusable stops across three screens against 21 on one. Splitting a five-field form does not make it shorter — it makes the user press *Next* twice to reach the same fields.

6. **Barcode prefill is the first action, not a helper.** The scan button is the first content control (the 8th tab stop, the shell owning seven) and comes first in the tab order even where it is drawn on the right of the field. A scan fills only the empty fields the product can fill — name, description, tags — names which ones it filled, never overwrites typed text, and moves focus to the quantity so the next step is the one the user came for. An invalid or unknown code is a toast, not a form error: nothing is wrong with the form. A refused camera or an unreachable lookup is the same warning, with the barcode field still typable — scanning is a shortcut, never the only way in.

7. **The first batch is written with the Item, in one transaction.** That needs two API changes, named below: `POST /api/items` accepts an optional `batch` and a client-generated `id`. Without it, the one-tap add is two writes that can half-succeed — an Item that exists with no stock, or a retry that duplicates it.

8. **Create is retried safely: the client names the Item.** The draft carries a UUIDv7 generated when the form opens, sent as `id` with the create, and Retry reuses it. A repeated `id` answers `200` with the original Item — its batch included — and writes nothing; the first create still answers `201` with its `Location`, and an absent `id` is generated server-side as today. The id travels in the body rather than in a header, so the transaction that writes the Item and its batch decides in one place. Without it, a save whose response was lost shows an error for an Item that exists, and Retry is how a household ends up with two.

9. **Quantity is a stepper, and the Item's total is not editable.** The batch's quantity is `− 1 +` around a numeric input, floor 1: the API refuses zero, and the stepper cannot offer it. The Item's `quantity` is the sum the server computes, drawn as a caption above the batch list and never as a field — a number that is derived is not a number to type. The stepper sets no ceiling of its own: above it the input is an ordinary integer field, and the API's `quantity: max` token is announced on the field like any other rule.

10. **Expiry is a native date field plus three shortcuts — Today, Tomorrow, In 7 days.** The shortcuts only write the field; the field stays the source of truth. A past date is allowed rather than blocked, because the API allows it and stock that expired is a real state the row must be able to show with the expired mark.

11. **Tags keep the control the app has: chips, suggestions and typed values.** The tags field is a chip input fed by `GET /api/tags` for suggestions and accepting any typed tag, one per Enter or comma, with duplicates merged case-insensitively — the rule the API applies. It sits in the same one disclosure on Add and Edit, and its errors are the field's own.

12. **Validation is per field and appears where the field is.** On blur, the field gets `aria-invalid="true"` and a message under it from the API's rule tokens (`required`, `max`, `min`, `date`, `exists`), and focus does not move — a person tabbing through a form is not interrupted by a field they have not finished with. On submit the same messages are drawn, one status line — *Check the marked fields* — appears, and focus moves to the first invalid field, which is the moment the form is being answered as a whole. Save is never disabled: a disabled button cannot say which field is wrong, and the user's first act on a form should not be hunting for why the button is grey.

13. **A failed save keeps everything the user typed.** The alert sits above the actions with **Retry**, which resubmits the same payload **and the same client-generated `id`**, so a create whose response was lost cannot become two Items; field values are never cleared by an error. A failed locations read is announced on the location field with its own Retry and leaves the rest of the form usable. **No locations at all is not a dead end**: the field says so and links to Locations. The shipped batch form names the problem — *Create a location before adding batches* — and disables Save, but the sentence ends there; the link is the difference.

14. **Quick Consume searches first and confirms in the row.** The search field is the first content control (8th stop) and is one Tab from the skip link; arriving on the route puts focus on the screen's `h1` as §6 requires, and the field is **not** autofocused, because a route change that silently moves focus into an input announces nothing and skips the heading. Results are Item groups, each with batch rows — location, expiry with its mark, remaining — and one action per row, **Consume 1** — the domain verb `consume` with its count made explicit, not a second verb. Confirming happens in that row, naming the Item, location, date and remaining count; **Consume** and **Cancel** are the next two stops (10th and 11th), Escape cancels, and no overlay is drawn. The modal the screens ship puts the same two buttons at the 12th and 13th stops behind a focus trap and covers the batch it is asking about.

15. **A consume is one unit, per action, every time.** The API consumes one unit per request and has no bulk endpoint; a quantity stepper would become N writes with no way to report which of them landed, and consumption history — the only thing that could restore a unit — is on the freeze list. The row updates from the response, the toast names the Item and the location, and `409 batch-unavailable` says the batch went and refreshes the list instead of failing the screen.

16. **Delete stays where it is understood.** A batch's Delete opens the shared confirm with the quantity, location and expiry it removes and the sentence *This cannot be undone*; the row is removed locally before the refresh so a failed read cannot repeat the write, the rule ADR 0004 fixed. An Item is still deleted from Items, where its batches are named too; the edit page has no Item delete.

17. **Nothing moves unless the screen is asked to.** No state change animates by default: the disclosure opens, the batch editor appears and the inline confirm replaces a button without a transition, so the reduced-motion path and the default path are the same code. If a transition is added later it carries `motion-safe:` and no meaning, as §5 requires.

18. **The screens are one layout in both locales at every width.** Nothing moves behind a control at one width and not another, and `pt-BR` gets the same composition with longer labels — the prototypes' only layout cost is the extra line a wrapped control takes, never a different field set.

19. **No new screen, route, dependency or token.** `/items/new`, `/items/:id` and `/quick-consume` keep their paths, `README.md`'s screen table keeps its three routes, and the Android shell sees the same origin and the same routes.

## What the prototypes measured

Every page was rendered at **320×800, 360×800, 390×844, 568×320, 640×360, 768×1024, 844×390, 1024×768 and 1440×900** — the widths of §3, in the orientation each role is drawn in — in `en`, and at **320, 390, 768 and 1440 px** in `pt-BR`: **546 measured renders**, plus **390 screenshots** across the nine sizes and the four scheme/locale combinations. Measurement and screenshots both came through Chrome's DevTools Protocol, so layout, focus order and images came from one engine.

### The same task, counted

"I bought milk" — an Item named, one batch of 2 in the Fridge expiring in a week. An activation is one press of a button, link or select; typing is not counted.

| | current | wizard | onepage |
| --- | --- | --- | --- |
| Screens | 2 (New Item, then the Item) | 3 | 1 |
| Writes | 2 | 1\* | 1\* |
| Activations | 6 (Save, open Item, Add batch, location, date shortcut, Save batch) | 3 (Next, Next, Save) | 1 (Save) |
| Focusable stops across the task | 14 + 23 = 37 | 12 + 14 + 11 = 37 | 21 |
| Document height at 320 px | 835 px, then 1512 px | 800 px per step | 1155 px |
| Stops to the first content action | 8 (name) | 8 (scan) | 8 (scan) |

\* with the `POST /api/items` prerequisite below; without it the wizard's Save is a second write too.

The page is taller because it holds the stock the shipped Item form does not: the alternative is not a shorter form, it is a second screen that is 1512 px tall.

### Tab stops and scroll to the primary action

| Screen | current | wizard | onepage |
| --- | --- | --- | --- |
| Add, stops from load | name 8, Save 14 — 14 focusables | scan 8, name 10, Next 12 — 12 | scan 8, Save 21 — 21 |
| Edit, stops from load | name 8, Save 15, Add batch 17, first batch Edit 18 — 23 | name 8, Save 15, Add batch 16 — 22 | scan 8, Add batch 12, first batch Edit 13, Save 20 — 20 |
| Scroll to Save at 320 px | 55 px | 30 px | 0, the actions are sticky |
| Scroll to Save at 844×390 (landscape) | **477 px** | 452 px | 0 |
| Batch editor open, document height at 320 px | 1877 px | 1474 px (a dialog) | 1611 px |
| Quick Consume results, focusables | 11 | 11 | 11 |
| Quick Consume confirm, focusables | 13, in a dialog | 13, in a dialog | 13, in the row |
| … its confirm and cancel stops | 12 and 13 | 12 and 13 | **10 and 11** |

§4's 8-Tab budget is met against the action that **starts** the screen's task — the reading ADR 0004 fixed when it counted Add item as the 8th stop on Items. On Add that action is the scan button and on Quick Consume the search field, each at the 8th stop; both would be 9th with the shipped per-screen **Back to items** link, which is why the prototypes dropped it in all three models and the decision leaves it out — it duplicated the Items destination at every width and spent the one stop the budget had left.

Read against Save, Add does **not** meet §4: Save is the 21st stop, and Edit's is the 20th. No screen on this shell can put a submit inside eight presses — the shell spends seven before `main`, and a submit follows the five fields it submits. Putting Save first in the tab order would ask a keyboard user to submit before filling anything, and it is rejected below. So the record states both numbers and claims the entry-action reading, which is the one §4's own rationale gives ("a design that buries Quick Consume behind a nav, a filter and a menu fails it"); if §4 is meant to include the submit, the criterion is what needs amending, and that amendment belongs to the criteria owner rather than to this form.

### What is on the page before scrolling, at 320 px

| | current | wizard | onepage |
| --- | --- | --- | --- |
| Add, fields above the fold | 4 of 4 — none of them stock | 2 of 2 on step 1 | 4 of 5 |
| Edit, fields above the fold | 5 of 5 | 5 of 5 | 2 of 2 |
| Fields behind a disclosure | 0 | 0 | 2 (description, tags) |
| Page overflow, `en` at nine widths and `pt-BR` at 320 / 390 / 768 / 1440 px | 0 px | 0 px | 0 px |
| Targets under 44 px | 0 | 0 | 0 |
| Targets under the 24 px floor | 0 | 0 | 0 |

The three tie on the two rules a page can fail outright — horizontal scrolling and target size — and they tie because all three are drawn from the same tokens: a 44 px control is the stylesheet's default, not a per-screen decision.

### The states

| State | current | onepage |
| --- | --- | --- |
| Add, saving | the form stays; Save reads *Saving…* and is disabled | the same |
| Add, save failed at 320 px | inline alert above the actions; 4 fields kept, Save 99 px below the fold, and no Retry — pressing Save again can duplicate the Item if the first write landed | inline alert above the sticky actions; 5 fields kept, Save 0 px away, and a Retry that resubmits the same `id` |
| Add, locations loading | — (the shipped Add screen has no location field) | the select is disabled with a status line, the rest of the form usable |
| Add, locations failed | — (the shipped Add screen has no location field) | the location field names the failure and offers Retry; the form stays usable |
| Add, no locations | — (the shipped Add screen has no location field); the batch form says *Create a location before adding batches* and disables Save, with no way to get there | the field says so and links to Locations |
| Add, camera refused or lookup offline | — (the shipped scan opens a scanner regardless) | the barcode stays typable and the lookup failure is a warning toast |
| Edit, Item loading | *Loading…* in place of the form | the same |
| Edit, Item load failed | the form is replaced by the alert and its Retry; nothing typed is at risk because nothing was drawn | the same, with the Item's name in the heading from the route when it is known |
| Edit, no batches | *No batches yet — this item has no stock*, with Add batch | the same, in the batch list's empty state |
| Edit, batch save failed | the editor stays open with its values and the alert inside it | the same |
| Edit, refresh after a mutation failed | a warning banner with Retry; the row was already removed locally so no write repeats | the same |
| Quick Consume, loading | skeleton + *Loading…* | the same |
| Quick Consume, no results | empty state naming the term | the same |
| Quick Consume, failed | alert + Retry, search still usable | the same |
| Quick Consume, consume failed | warning toast for `409`, error toast otherwise, list refreshed | the same, with the row's remaining count refreshed |

## What the prototypes changed

- **The wizard lost.** It looked orderly on paper; measured, it is 37 stops across three screens and two extra activations for five fields. Its one advantage — a small page per step — is a page of 800 px whose content the onepage version shows at once.
- **The back link went**, in every model, after the stop counts showed it was the only thing between the shell and §4's 8-Tab budget. The Items destination is one tap away at every width.
- **The duplicate scan button went.** The first onepage draft drew a large Scan button above a barcode row that carried a second one; two controls for one action is the per-row Edit button ADR 0004 removed, in another place.
- **The modal lost to the inline confirm.** Both cost two activations, so the decision came from the rest: the modal's buttons are stops 12 and 13 behind a trap, the row's are 10 and 11, and at 320 px the modal covers the batch it is asking about. The inline confirm adds 132 px to the document at 320 px while open and nothing at all while closed.
- **The batch editor moved into the list.** Above the table it pushes every existing batch down by an editor's height and separates the new row from the rows it will join; inside the list it lands where the row will.
- **The no-locations dead end was found by drawing the empty state**, not by reading the code: the shipped batch form says *Create a location before adding batches*, disables Save, and offers no way to get to Locations. The decision names the link the implementation owes.

## Rejected

| Option | Why not |
| --- | --- |
| Three-step wizard (Add on three screens) | Two extra activations and two extra screens for five fields; 37 focusable stops across the steps against 21 on one page; *Next* is a navigation decision the user did not come to make. |
| Keeping Add and stock as two tasks | The shipped flow: two writes, two screens, six activations, and an Item that exists with no stock if the second step is abandoned — the half-state the API allows and the screen should not encourage. |
| An editable Item quantity | `quantity` is the sum the server computes from the batches; typing it would either write nothing or need a new endpoint, and the number would disagree with the rows below it the moment a batch changed. |
| Description and tags always visible | Two optional fields between the name and the stock pushed the first batch below the fold at 320 px and added four stops to reach it; they are the only fields with no bearing on whether the Item can be saved. |
| Putting a required field behind the disclosure | A required field you cannot see is a hidden step, not progressive disclosure; the disclosure holds only what is optional by the schema. |
| A batch editor in a dialog | The editor is three fields and lives with the list; a dialog hides the batches it is adding to, traps focus, and at 320 px is the tallest thing on the screen. |
| A column chooser on the batch list | The created-at column is the only one it hides and nobody compares creation dates; ADR 0004 removed the same menu from Items. |
| A confirm dialog for Quick Consume | It costs two more stops behind a focus trap and covers the batch it names; the row already says location, date and remaining, so the confirmation can say the same thing in place. |
| A second verb — *Take* — for consuming | `consume` is the domain's word in the API, the schema and the shipped screen; the button makes the count explicit instead (Consume 1), and a glossary-free synonym would make one action look like two. |
| A quantity stepper for a consume, sent as N requests | The API consumes one unit per request and has no bulk endpoint; N writes can half-land, and the screen would have to report which units went with no way to read it back. |
| Undo after a consume | Consumption history is frozen, and the last unit's consume deletes the batch, so there is nothing left to restore. The confirmation is the safety, not the undo. |
| Partially disabling Save until the form is valid | A grey button cannot say which field is wrong; the error and its focus are the explanation. |
| Keeping the per-screen Back link | It duplicated the Items destination at every width and spent the one stop §4's 8-Tab budget leaves for the screen's own action. |
| A separate "Add stock" screen opened after creating an Item | The second task is the same task; splitting it is what makes the first write half a workflow. |
| An `Idempotency-Key` header with a stored response table | A second table, an expiry job and a header layer for one endpoint, when the Item already has a unique id: a client-chosen UUIDv7 makes the create idempotent with the primary key that exists. |
| Treating the one transaction as enough for Retry | A transaction makes the Item and its batch atomic; it does nothing for a request whose response was lost, which is the exact case a Retry button exists for. |

## The API prerequisites

Two changes, named here rather than smuggled into a screen, and neither made in a prototyping ticket:

1. **`POST /api/items` accepts an optional first batch.** The body gains `"batch": {"location_id": "…", "expires_at": "2026-12-12", "quantity": 2}`, validated with the same rule tokens as `POST /api/items/{id}/batches` (`location_id: required|exists`, `expires_at: required|date`, `quantity: min|max`), written in the same transaction as the Item. The response is the Item detail with its one batch and the computed `quantity`, `batch_count` and `earliest_expiration`. Omitting `batch` keeps today's behaviour exactly, and `PATCH` does not accept it: an edit changes the Item, and stock is changed by the batch endpoints. A failed batch validation fails the whole request with `422` and creates no Item.

   It is an embedded child on the create body, not a second route: the route tables do not change and no `readOnly` or filter rule is bent. Whether ADR 0001's register wants that composition written down as a deviation is a question the implementing pull request puts to the API pass, and the register is where the answer goes.

   Without it, the one-page add is two writes, and the difference between the decision and the shipped flow is only how the two writes are arranged.

2. **`POST /api/items` accepts a client-generated `id`.** Optional UUIDv7 text — the shape `internal/ids` writes — validated like any other field; a value that is not that shape is `422` with the rule token `format`, which joins D18's list. A create whose `id` already exists writes nothing and answers `200` with the existing Item detail, batch included, carrying no `Location` (nothing was created, per `api.md`'s rule); a first create keeps its `201` and its `Location`. The existence check and the insert are one statement, so two concurrent retries cannot both create, and an absent `id` is generated server-side exactly as today. This is what makes decision 13's Retry safe, and it is the only id the SPA has to know before the server answers.

A transaction alone is not enough for the Add flow: it protects the Item and its batch from each other, not the user from the network. The lost-response retry is the second half, and it is idempotency rather than atomicity.

`docs/api.md`, `docs/openapi.yaml` and the handler tests change with it, in the pull request that implements the screen — as ADR 0003's Items row did. No other endpoint changes: batches, consumptions, search and locations stay as they are.

## Consequences

- `ItemFormView` becomes one screen for both create and edit, with the first batch in the create payload; the Batches card loses its **Columns** disclosure and keeps its own list. The two strings that menu used, `common.columns` and `common.created`, stay: the Users, Items and Locations screens still use both, and a locale entry loses its key only when the last screen does.
- Two components arrive where there were fragments: a **batch editor** used inline for new and existing rows, and a **quantity stepper**; the shared confirm dialog keeps its job and its wording rules.
- `QuickConsumeView` replaces its result tables with batch rows and an inline confirm, and its action reads *Consume 1*; the tiered search, the `?search=` binding, the debounce and the `409` handling are untouched.
- `api.ts`'s `ItemInput` gains the optional `batch` and `id`, and `createItem` sends both; the draft's UUIDv7 is generated when the form opens, so a Retry and a second press send the same one.
- `README.md`'s screen table keeps its three routes; its Item form row is re-read with the implementation, and corrected there if "batches with expiry dates and quantities" stops describing what Add does. `docs/REWRITE.md`'s deviation rows land with the implementation, as ADR 0003's and 0004's did.
- [`docs/ux-criteria.md`](../ux-criteria.md) §12 gains a pointer to this record for the add/edit and consume workflows.
- The Android shell is untouched: the same origin, the same three routes, and its digest links keep meaning what they say.
- No dependency and no bundle-size consequence: no library, no new token, no new route.

## Evidence

The three workflows were generated from one script on one stylesheet and rendered through Chrome's DevTools Protocol for both measurement and screenshots. The prototypes are decision aids and are not committed: what survives is this document. Its stop counts and activation counts are reproducible from the composition it fixes — five fields on Add, two of them behind one disclosure, one Save, one scan; four fields per batch row and an editor with three — while its pixel figures are the prototypes' own and are not, since the stylesheet and pages they came from are not kept. As §11 says, the gates are what the implementation is held to: the axe sweep, the declared pair list and the motion sweep, none of which a prototype owes. The +30 % pseudo-locale of §8 was not generated either — `pt-BR` at 320 px stands in for the width half of it — and the `pt-BR`, 200 % zoom and reduced-motion passes are what the implementing pull request runs for real. This is the same trade ADR 0003 and ADR 0004 made, and the prototype's pages and measurement table are linked from [#611](https://github.com/marcelorodrigo/freshguard/issues/611) with the summary of the verdict.
