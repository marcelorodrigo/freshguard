# ADR 0007 — The secondary and authentication screens extend by role

- **Status:** accepted. Locations, Members and Profile are rebuilt as the first redesigned Item screens land; the auth screens move to one frame in the same sweep, and this document is what their tickets are held to.
- **Date:** 2026-12-09
- **Baseline:** the seven secondary screens that ship — Locations, Members, Profile, Login, Setup, Password reset and Change password — inside the ADR 0003 shell on the ADR 0002 tokens and the ADR 0006 component layer, judged against [`docs/ux-criteria.md`](../ux-criteria.md). [Extend the design system to secondary and authentication screens](https://github.com/marcelorodrigo/freshguard/issues/613) is the decision; it follows [#604](https://github.com/marcelorodrigo/freshguard/issues/604).

## Context

The redesign fixed the daily surfaces first: the shell and the home in [ADR 0003](0003-navigation-and-home.md), discovery in [ADR 0004](0004-items-discovery.md), add/edit/consume in [ADR 0005](0005-add-edit-and-quick-consume.md), the component layer in [ADR 0006](0006-component-and-icon-strategy.md). Every other screen still looks like the panel: a table with checkboxes and a column chooser, a modal for every form, a floating card for every auth route, and three cards on Profile. The question is not whether those screens get redesigned — it is how much of the system each one earns.

Seven screens, three jobs, and a very uneven footing:

- **Management** — Locations at `/locations` and Members at `/users`. Both are paged collections with a search, a sort, a create/edit form and a delete. Locations carries a hierarchy (`parent_id`, cycle-checked), a per-location notification window (`expiration_notify_days`), a stock count that refuses deletion, and a per-row bulk delete; Members carries `is_admin`, the self-delete and last-admin refusals, and a temporary-password sentence. Members is admin-only and lives in the account menu (D34), not in the three destinations.
- **Settings** — Profile at `/profile`: name, email, password, the language switch, the scheme switch and sign out, in three cards: one Save after the details and password cards, and a third card whose preferences apply on press.
- **Authentication** — `/login`, `/setup`, `/password-reset/:token` and `/change-password`. There is no mail in the system (D5): recovery is a single-use link printed by `freshguard user password <email>`, or a temporary password an administrator sets, which lands the user on the `must_reset` gate. Login starts a 60-second cooldown after five failed attempts, and the server allows ten attempts per fifteen minutes before it answers `429`.

What every one of them has to keep: an administrator's role rules, both locales, all three scheme preferences, the recovery paths, per-field validation from the API's rule tokens, and every capability the shipped screen has. The bar is [`docs/ux-criteria.md`](../ux-criteria.md) — the axe ruleset, the declared token pairs, the widths of §3, the 44 px target and 24 px floor, the skip link and the 8-Tab budget of §4, the four states of §7 — and the two task scenarios these screens own: **#4 Where is it?** (Locations → Items filtered to one Location) and **#5 First run on a phone** (setup probe → login → home).

Three models were built on one stylesheet, one data set and the same copy, so the variable is composition and not taste:

- **current** — the shipped screens: a table with a checkbox column, a column chooser, a modal form, the auth card and the three profile cards.
- **page** — management is ADR 0004's row at every width and the form is its own route with sticky actions; Profile is one page whose optional password fields sit behind one disclosure; the auth screens are one framed column.
- **inline** — the same rows, but the form is inserted into the list, at the head for a create and at the row for an edit, the way ADR 0005 inserts the batch editor.

## Decision

1. **The seven screens are three roles, and each role reuses a pattern that is already decided.** Management screens are **collections**, so they take ADR 0004's row and its URL contract. Every management and settings form is **one page per intent**, so it takes ADR 0005's page, its sticky actions and its validation rules. The auth screens are **one frame**, because four screens with three fields each do not earn four compositions. No new pattern, no new component primitive and no new token arrives with this record.

2. **Locations and Members are rows at every width, not tables.** One row per record, two controls (Edit and Delete), a search, **one sort control** and Previous and Next over the keyset cursor, with `?q=`, `?sort=` and `?cursor=` in the URL — ADR 0004's collection contract, which `collection.ts` already implements for all three lists. The sort `<select>` offers the keys the shipped headers offer, each in both directions: name, created and updated for Locations; name, email, role and created for Members. The column chooser goes, because the only thing it hides is `created_at`/`updated_at` and nobody compares them. Measured at 320 px in `en`: the shipped Locations table is **34 focusable stops and 1174 px** of document, the row is **23 stops and 1142 px**; at 1440 px the table is still 34 stops. The table also draws a **13 × 13 px checkbox on every row plus one for select-all** — seven on the prototype's six-row page — at every width, which is below §3's 24 px floor; the row has no control under 44 px at any width.

3. **Selection stays a mode, and only Locations has one.** Locations keeps its per-row `DELETE` loop behind the toolbar's **Delete selected** (the shipped rule: a location that still holds stock is kept and named, the rest go), and the row grows a checkbox only while that mode is on — ADR 0004's rule. Members keeps no selection: the shipped screen has none, and a household's member list is five rows.

4. **A location's place in the tree is a path in the row, not a tree widget.** The row reads name, then `Fridge › Door` for a child, then the stock (`3 batches`, `No stock`) and the notification window. The parent field on the form keeps its type-to-filter search and the cycle rule the API enforces, and deleting a parent still turns its children into root locations, with that sentence in the confirm. A tree of disclosures was rejected: a household has six locations, the shipped parent column already reads as one name, and a tree is a composite widget with arrow, Left and Right semantics of its own for a relationship one path string answers.

5. **The form for a location or a member is its own route, with the actions stuck to the bottom.** `/locations/new`, `/locations/:id`, `/users/new`, `/users/:id` — the row's Edit opens the edit page (the name stays text), and the page carries a 44 px breadcrumb back to the collection. Measured at 320 px: the page's first field is the **9th stop** and its Save the **14th**, in 800 px; the shipped modal appends the same form after the whole collection, so its first field is the **19th** stop and its Save the **24th**, behind a focus trap; the inline editor is **1664 px**, its Save lands under the fixed destination bar, and an edit leaves 3 of 4 fields above the fold against 4 of 4. Members repeat it — first field 9th against 13th in a dialog and 14th inline, Save 14th against 18th and 19th — and the inline editor leaves 2 of 4 fields above the fold at 320 px. The create page at 320 px is 800 px in `en` and 809 px in `pt-BR`: the page fits, and the dialog only looks cheaper because it hides the list and the form's own position under an overlay.

6. **Delete is always a control; the refusal is explained in the confirm.** The shipped screens refuse by drawing a **disabled** Delete, and the reason is not reachable: Locations puts it in a `title` on a span wrapping a disabled button, and Members puts it in an `aria-label` on the button itself, which browse mode announces but Tab never reaches and touch never shows. The last-administrator refusal is not a control at all today — the request fails and a toast says why. Both refusals move into the shared confirm: a location that holds stock names the batch count, says to remove or move them, and offers **See its batches** — a link to `/items?location=…`, which ADR 0004's filter already answers — plus Cancel; deleting yourself, or the last administrator, names the rule and offers only Cancel. The API is unchanged: it still refuses, and the dialog is the sentence in front of that refusal instead of an attribute on the control it disabled.

7. **The screen is called Members, and the route is still `/users`.** Every label — account menu, title, search, empty state, toasts — says *Members*, which is the word `README.md`'s screen table already uses for the household's people; the route, the API's `/api/users` and `session.user` are untouched, so nothing changes on the wire. The role is a **Select** of Administrator and Member (`@ui-sdk/vue`'s Select through a wrapper), not the shipped checkbox: a checkbox models two states, one of which is a role with consequences for every location. On your own record the select is disabled with the reason as programmatic help text, not in a tooltip; the last-administrator rule stays server-side and lands as the field's rule token.

8. **Profile is one page, one Save, and device preferences that apply on press.** Three sections: **Your details** (name, email), **Change password** behind one disclosure, and **Preferences** (Language, Appearance). The first two share the sticky **Save**; the two preferences write on press and say they are stored on this device, because they are `localStorage` values and not API fields. Sign out is its own section with its sentence, outside the form. Measured at 320 px: **17 focusable stops and 1036 px** against the shipped **19 stops and 1223 px**, Save the **11th** stop against the 13th, and the loaded page exposes 2 fields instead of 5 before the optional ones are asked for — ADR 0005's rule (required on the page, optional behind a disclosure) applied to a screen that had it backwards. The shipped Profile runs two save models on one page: one Save after the details and password cards, and language and scheme that apply on press in a third.

9. **All four authentication screens are one frame: brand, `h1`, an optional intro, the fields, one primary action, one secondary sentence.** No card. The raised sheet is the dialog's surface (ADR 0006), and a page that happens to be signed out is not a dialog; the frame is a column of at most 384 px, top-aligned below 768 px and centred above it, so the 320 px field width is the same and only the elevation goes. Measured, the card and the frame tie exactly — 3 focusable stops with submit at 3 on Login, 5 with submit at 5 on Setup — so this is a structural choice, not a stop-count one: one frame for `/login`, `/setup`, `/password-reset/:token` and `/change-password`, and no second auth layout to keep in step.

10. **The auth frame carries no scheme and no language control.** Both preferences are already in force before the first field: `web/index.html`'s pre-paint script applies `freshguard.theme`, and the i18n instance reads `freshguard.locale` and otherwise the browser's own languages, so `/setup` opens in `pt-BR` for a `pt-BR` browser and in the stored scheme on every route. A three-segment switch on a sign-in page would be a second control for a decision already made, and it would spend two stops before the first field. The header keeps the scheme switch and Profile keeps both — that is the "preserved" half, and the frame's copy still goes through every locale key.

11. **Login keeps its two protections, and they are the one disabled submit in the app.** Five failed attempts start a 60-second client cooldown, and a `429` from the server's bucket — ten attempts per fifteen minutes per address and email — starts the same one; the submit is disabled and the reason is the visible status line with the countdown, alongside the filled fields. That is different from a form disabled for an invalid field (ADR 0005 forbids that): here the client genuinely cannot act, and the sentence says so.

12. **Recovery keeps the two paths, and every state of them has words.** `/password-reset/:token` draws checking, invalid-or-used and done in the one frame; invalid and done both offer **Go to sign in** as the single primary action. Login carries the sentence that there is no self-service reset, so a locked-out person is told the path is an administrator or the printed command rather than hunting for a link that does not exist. `/change-password` stays the `must_reset` gate with its sign-out escape, and Profile's disclosure is the voluntary path.

13. **Validation and the states are ADR 0005's, unchanged, on these screens too.** Per-field messages on blur from the API's rule tokens, `aria-invalid` plus `aria-describedby`, focus to the first invalid field on submit, Save never disabled for a field, a failed save keeping every typed value with Retry. Each collection owes loading, empty, error and no-results; each form owes a load failure and a save failure; the auth screens owe the error alert and the cooldown. Text carries the state; the toast host stays `aria-live="polite"`; a route change updates `document.title` and moves focus to the screen's `h1`.

14. **Effort is unequal on purpose, and the record says which screen got what.** The representative screens — Locations, its form, Members, its form, Profile and Login — were drawn and measured at the nine viewport sizes ADR 0003–0005 use — §3's six widths, each in the orientation its role is drawn in — and screenshotted in four scheme/locale combinations at two anchors. The rare ones — empty, blocked-delete, error, setup, reset, change password — were drawn once and measured at 320, 390, 768 and 1440 px in both locales, which is the whole of what a screen with no layout decision in it owes. Nothing inherits "probably fine": a screen not measured at a width is a screen whose composition is the same at that width.

15. **No new token, dependency, destination or API change.** The rows, pages and frame are wrappers over the ADR 0006 layer on the ADR 0002 tokens; the shell and its three destinations are untouched, Members staying in the account menu. Two form rows are added to `README.md`'s screen table — Locations form and Member form — covering four routes (`/locations/new`, `/locations/:id`, `/users/new`, `/users/:id`), and no API endpoint changes: unlike ADR 0005, this record asks the server for nothing.

### The fidelity table

| Screen | Widths | Locales | Schemes | Why |
| --- | --- | --- | --- | --- |
| Locations, its form, Members, its form, Profile, Login | all nine of §3 | `en`, `pt-BR` at four anchors | light and dark | these carry the decisions |
| Locations empty, delete blocked, editor error, Login error | four anchors | both | light | one state each, no composition |
| Setup, password reset, change password | four anchors | both | light and dark at two anchors | three fields in one frame |

## What the prototypes measured

**84 pages, 441 measured renders, 330 screenshots** — 3 models × 2 locales × 14 screens; 3 models × (7 representative screens × 9 sizes in `en`, plus 4 anchors in `pt-BR`, plus 7 rare screens × 4 anchors × 2 locales); and every representative screen at the nine sizes and four scheme/locale combinations at two anchors, with the rare screens at those two anchors. Every page was rendered at **320×800, 360×800, 390×844, 568×320, 640×360, 768×1024, 844×390, 1024×768 and 1440×900** in `en`, and at **320, 390, 768 and 1440** in `pt-BR`; measurement and screenshots both came through Chrome's DevTools Protocol, so layout, focus order and images came from one engine. Representative screens took the full set, rare ones the anchors, as the fidelity table says.

### What one screen costs at 320 px

| Screen | current | page | inline |
| --- | --- | --- | --- |
| Locations, focusable stops | 34 | **23** | 23 |
| Locations, document height | 1174 px | **1142 px** | 1142 px |
| Locations, targets under 44 px / under 24 px | 14 / 7 | **0 / 0** | 0 / 0 |
| Locations, first row's Edit at stop | 14 | **11** | 11 |
| Create location, stops to the first field / to Save | 19 / 24 | **9 / 14** | 11 / 16 |
| Create location, document height | 826 px | **800 px** | 1664 px |
| Edit location, stops to the first field / to Save | 19 / 24 | **9 / 14** | 13 / 18 |
| Edit location, fields above the fold | 4 of 4 | **4 of 4** | 3 of 4 |
| Members, focusable stops | 19 | **16** | 16 |
| Edit member, stops to the first field / to Save | 13 / 18 | **9 / 14** | 14 / 19 |
| Edit member, fields above the fold | 4 of 4 | **4 of 4** | 2 of 4 |
| Profile, stops / Save at / document height | 19 / 13 / 1223 px | **17 / 11 / 1036 px** | 17 / 11 / 1036 px |
| Login, stops / submit at | 3 / 3 | **3 / 3** | 3 / 3 |
| Setup, stops / submit at | 5 / 5 | **5 / 5** | 5 / 5 |

No page at any width in either locale scrolled horizontally: **zero overflow in 441 renders**, including `pt-BR` at 320 px, where Locations grows to 1188 px and the create page to 809 px. The shipped Locations screen is the only composition that fails a target rule, and it fails it at every width because the checkboxes are drawn by the table and not by the stylesheet.

### The stops, read against §4

The shell spends seven focusable stops before `main` — skip link, brand, scheme switch, account menu, three destinations, as ADR 0003 counted them. **New location** is the 8th stop on both collections in `page`, so the first task-starting action is inside the 8-Tab budget; in the shipped table it is the 8th too, and its first row's Edit is the **14th** against the row's **11th**. On a form, Save cannot be inside eight presses — it follows the fields it submits — so the record states both numbers, as ADR 0005 did: the page's first field is the 9th stop and its Save the 14th, against 19th and 24th inside the modal. Profile's Save is the 11th, and Login's submit the 3rd.

### The states

| State | current | page |
| --- | --- | --- |
| Locations, loading | `Loading…` under the empty toolbar | skeleton rows, status line |
| Locations, empty | dashed box with the sentence and **New location** | the same, with the first job named in the sentence |
| Locations, no results | sentence naming the search, the term still in the field | the same, in the row collection's empty state |
| Delete, location holding stock | disabled Delete with a `title`, and a toast if a bulk delete hits it | the confirm names the batch count, the way out and **See its batches** |
| Delete, self or last administrator | a disabled Delete with an `aria-label`, and a toast when the last administrator's delete fails | the confirm names the rule and offers Cancel |
| Form, validation | first message drawn, `aria-invalid` missing | message under the field, `aria-invalid`, focus to the first invalid field |
| Form, save failed | alert inside the modal, values kept | alert above the sticky actions, values kept, **Retry** |
| Profile, saved | a toast from the form's Save, and nothing said about the preferences | a toast, and the preferences say where they are stored |
| Login, five failures | alert, then a 60 s cooldown with a status line | the same, one frame |
| Reset, checking / invalid / done | three branches in one card | three branches in one frame, one primary each |
| Members, empty | sentence and body only, with no way to add from the empty state | the sentence and **New member** |

## What the prototypes changed

- **The inline editor lost at the phone width**, which is not what ADR 0005 found for the batch editor: a location's form is four fields plus a parent select, and inserted into the list at 320 px it turns an 800 px page into 1664 px, buries Save under the fixed destination bar, and pushes the collection it belongs to out of sight. A three-field batch editor is not a four-field location; the pattern is per-intent, not per-field.
- **The dialog's real cost is ten stops**, not the overlay: its form is appended after the collection, so the first field is the 19th stop and Save the 24th behind a focus trap, against the 9th and 14th on a page — and the list underneath is unreachable while it is open.
- **The breadcrumb was 16 px tall** in the first page draft — a `59 × 16` link under §3's 24 px floor — and became a 44 px control; the corrected draft is what the numbers above measure. A back link that is drawn to look like a caption is still a control.
- **The scheme switch was tried on the auth frame and removed.** With it, the frame's submit sat one stop later than the card's, for a preference that storage and the pre-paint script already apply. Removing it also made the card and the frame tie, which is why the auth decision had to be argued on structure instead of on stops.
- **The checkbox floor was found by counting, not by looking**: the shipped table's 13 px checkboxes are invisible in a screenshot at 1440 px and are below the floor at every width.
- **The "See its batches" link was found by drawing the blocked confirm.** The API already refuses the delete; the useful answer is where to go, and `/items?location=` is a filter ADR 0004 already ships.
- **The two save models on Profile were visible only side by side**: one Save for the details and the password, and two preferences that save themselves — two models on one page, and nothing in the markup tells them apart.

## Rejected

| Option | Why not |
| --- | --- |
| Keeping the tables, and hiding columns harder | 34 focusable stops against 23, a 13 px checkbox on every row plus select-all below the floor, and a column chooser whose only content is two audit columns. ADR 0004 already removed the same menu from Items. |
| A location tree with disclosure per node | A composite widget with its own arrow-key semantics over six records, where the shipped parent column already answers "where is it" with one name; the path in the row keeps the relationship visible without a second navigation model. |
| Forms in a dialog | The first field at the 19th stop and Save at the 24th, behind a trap, instead of the 9th and 14th; the collection unreachable underneath; and at 320 px the modal is taller than the page it covers. |
| The inline editor for management forms | 1664 px at 320 px, Save under the fixed bar, 3 of 4 fields above the fold for an edit. ADR 0005's batch editor is three fields inside the list it edits; this is a page. |
| A disabled Delete with the reason in a `title` or an `aria-label` | Neither is reachable: Tab skips the control, a `title` is not announced or read on touch, and the `aria-label` sits on the control nobody can focus. The confirm can say the sentence and offer the way out. |
| Keeping the role as a checkbox | A checkbox says on/off; a role says Administrator or Member and changes what a person can do. Two states that are not symmetric get a select. |
| A tree-scoped location filter on the delete dialog | The batch list is one location's, and `/items?location=` already means exactly that; a descendant filter is a new API parameter for a refusal message. |
| Keeping the auth card | It ties the frame on every measured number and re-imposes a dialog's raised sheet and shadow on a page; the card also keeps four screens on their own composition. |
| A scheme or language switch on the auth frame | Both preferences are already applied before the first paint, from `localStorage` and the browser's languages; the switch is a second control for a decision already made, and it costs two stops before the first field. |
| Renaming `/users` to `/members` | The route, the API and `session.user` are the wire's vocabulary; only the labels are the household's, and changing both is a redirect and a contract change for a word. |
| A Members destination in the navigation | D34 fixed three destinations, and Members is admin-only: a destination that most of the household cannot use is a fourth stop in the bar for a rare job. The account menu keeps it. |
| One layout per auth screen, as today | Four compositions to keep in step for three fields each; the frame is the same at login, setup, reset and change-password, and the states are the difference. |

## Consequences

- **Routes.** Four form routes join the SPA: `/locations/new`, `/locations/:id`, `/users/new`, `/users/:id`. `README.md`'s screen table gains the two form rows, and the Locations row's "tree you can edit" is re-read with the implementation. The three destinations, the account menu and the Android shell are untouched: the same origin, the same routes it links.
- **Components.** `LocationsListView`, `UsersListView` and `ProfileView` lose their tables and card stacks and compose ADR 0006 wrappers — `Select` for the parent and the role, `Field` for every field, `ConfirmDialog` for both refusals, `Disclosure` for the password section, `ModalDialog` nowhere on these paths. `AuthLayout` becomes the frame and keeps its slot and props. A location page and a member page are new views, and `UsersListView`'s title strings move to *Members* while its route does not.
- **Copy.** New keys in both locales: the delete refusals with their way out, the members renaming, the preferences' "saved on this device" sentence, and the auth frame's secondary sentences. `locations.deleteDisabledTooltip` and `users.selfDeleteTooltip` retire with the disabled buttons; a locale entry loses its key only when the last screen using it does.
- **Docs.** D37 carries the summary in [`docs/REWRITE.md`](../REWRITE.md), and [`docs/ux-criteria.md`](../ux-criteria.md) §12 gains this record as the pointer for the secondary and authentication screens. A user-visible difference from the panel — Members naming, the delete refusal's wording, the preferences' device scope — lands in the deviations table with the implementation, as ADR 0003's and 0005's did.
- **Gates.** The implementation owes what the prototypes do not: the axe table for these screens, both schemes' token pairs, the motion sweep, the `pt-BR`/200 % zoom/reduced-motion passes, and the first-run walk of §10 scenario 5 on a phone. A prototype paints; it does not prove.
- **No dependency and no bundle consequence**: no library, no new token, no new route outside the SPA.

## Evidence

The three models were generated from one script on one stylesheet and rendered through Chrome's DevTools Protocol for both measurement and screenshots; the prototypes are decision aids and are not committed, and what survives is this document. Its stop counts, target counts and field counts are reproducible from the composition it fixes — a row with two controls, a four-field page with a sticky Save, a three-field frame — while the pixel figures — document heights included — are the prototypes' own and are not, since the stylesheet and pages they came from are not kept. The +30 % pseudo-locale of §8 was not generated either; `pt-BR` at 320 px stands in for the width half of it, and the pseudo-locale, the 200 % zoom and the reduced-motion pass are what the implementing pull request runs for real. This is the trade ADR 0003, 0004 and 0005 made, and the prototypes' pages and measurement table are linked from [#613](https://github.com/marcelorodrigo/freshguard/issues/613) with the summary of the verdict.
