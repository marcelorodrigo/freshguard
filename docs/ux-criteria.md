---
title: UX acceptance criteria
summary: "The bar every redesigned screen clears: WCAG 2.2 AA with the axe ruleset that proves it, the token-pair contrast thresholds, the widths and touch targets, the keyboard and motion rules, the states a screen owes, the localization and Android-shell limits, and the five task scenarios a prototype is judged against."
audience: developer
section: Reference
specs: []
screens: []
order: 50
---

# UX acceptance criteria

The redesign of the SPA is measured, not judged. This document is the bar: every screen clears it, and each criterion is either a check CI runs or a step the release checklist walks. It is the answer to [#607](https://github.com/marcelorodrigo/freshguard/issues/607), and the contract the redesign's implementation tickets cite.

The bar applies to **every route the router registers** — the four unauthenticated screens (`/setup`, `/login`, `/password-reset/:token`, `/change-password`), the eight signed-in ones, and the four form routes [`docs/adr/0007`](adr/0007-secondary-and-authentication-screens.md) adds (`/locations/new`, `/locations/:id`, `/users/new`, `/users/:id`). There is no tiered version and no named exception: a bar with exceptions is not a bar, and covering a login screen costs one row in a test table.

Prototypes are judged by the **task scenarios** in [§10](#10-core-task-scenarios) and nothing else. They are decision aids; they are not bound by the gates below and do not ship.

## 1. Conformance target

**WCAG 2.2 AA**, nothing more and nothing less. The automated sweep runs axe with exactly these tags:

```text
wcag2a  wcag2aa  wcag21a  wcag21aa  wcag22aa
```

No `best-practice`, no `experimental`. The ruleset is pinned here so an `axe-core` upgrade cannot silently move the bar.

`color-contrast` is **disabled** in the jsdom sweep. jsdom does not paint, so the rule would either always pass or flap; contrast is proven by the token-pair test in §2 instead.

## 2. Contrast

A **declared list of token pairs** — not the cross-product of every token against every other — checked exhaustively over that list, once per scheme.

| Thing | Threshold |
| --- | --- |
| Body text | **4.5 : 1** |
| Large text (≥ 24 px, or ≥ 18.66 px bold) | **3 : 1** |
| Non-text UI that carries meaning — borders, icons, state indicators | **3 : 1** |
| Focus indicator against its adjacent colour | **3 : 1** |

Each pair is measured against its **immediate** surface, and nesting is allowed only in the declared order `surface` → `surface-raised` → `surface-muted` → `surface-inverse`. A legal nest is legal by construction; a pair no screen can legally compose is not required to pass.

The list carries one annotation per pair naming where it is used. Adding a pair is how a new colour relationship enters the palette — an unlisted pair is a palette that has not been proven, and an unused pair costs nothing.

The cross-product was rejected because it fails on legitimate decorative uses (`ink-faint` on `surface-muted`) and forces either the palette or the rule to bend — the failure mode that kills contrast tests. Exhaustive **over the list**, not over the space.

Both schemes are checked. `prefers-contrast`, high-contrast palettes and any third scheme are on [the freeze list](REWRITE.md#freeze-list), so the two branches are the whole surface.

## 3. Responsive and touch

Canonical widths, each in **portrait and landscape**:

| Width | Role |
| --- | --- |
| **320** | reflow floor — WCAG 1.4.10, the equivalent of 1280 at 400 % zoom |
| **360** | design floor, the smallest phone the shell targets |
| **390** | phone |
| **768** | tablet portrait |
| **1024** | tablet landscape, small laptop |
| **1440** | desktop |

At every width: **no horizontal scrolling**, with one exception — a data table may scroll inside its own container, never the page.

Touch targets: **≥ 44 × 44** for rows, primary actions and anything reachable inside the Android shell; **≥ 24 × 24** as the absolute floor (2.5.8) for dense desktop-only controls that cannot afford 44. Two sizes rather than one: 44 everywhere inflates desktop density for no gain, 24 everywhere fails the thumb.

## 4. Keyboard and focus

AA, plus four rules of this project's own:

- Offline dialogs **trap focus** and **return it to the invoking control** on close.
- **ESC** closes any modal or overlay.
- The screen's **primary action is reachable within 8 Tab presses from load**, and every row or list item is a control activated by **Enter and Space**.
- The **first Tab stop on a signed-in screen is a skip-to-content link**.

**No single-key global shortcuts** — 2.1.4, plus they collide with the browser's.

The 8-Tab budget is what keeps "attention-first" honest: a design that buries Quick Consume behind a nav, a filter and a menu fails it, and a reviewer can count the presses.

## 5. Motion

- `animate-*`, `transition-transform`, `transition-all`, and any transition of `translate-` / `scale-` / `rotate-` **must carry a `motion-safe:` prefix**, enforced by a source sweep in the shape of `web/src/style.test.ts`.
- **Opacity and colour transitions are exempt.** Reduced-motion users still need state feedback; hiding fades makes the UI feel dead and buys nothing.
- `scroll-behavior: smooth` is **banned outright**.
- No motion carries meaning on its own.

Today the split shows up as `motion-safe:transition-[opacity,scale]` on the dialog panel in `web/src/components/dialogChrome.ts`, an opacity-only fade on its backdrop and on the toast, and `motion-safe:animate-pulse` on the loading skeletons — so a reduced-motion reader gets the same states with no movement at all.

## 6. Announcement and route changes

- Every async failure has a **text** path; no state is signalled by colour or icon alone.
- The toast host stays the announcement path and stays **`aria-live="polite"`**. Asserting over an open dialog is worse than a half-second delay.
- Inline field errors are programmatically associated: `aria-invalid` plus `aria-describedby`.
- On every route change, **`document.title` updates** and **focus moves to the new screen's `h1`** — focused programmatically, never tabbable. An SPA otherwise tells assistive tech nothing about where it went.

## 7. States

Every screen defines **loading**, **empty**, **error**, and — where it has a search or a filter — **no-results**. Each is asserted through a `data-test` hook in Vitest, and no state transition shifts layout under the pointer.

## 8. Localization

- Text survives **200 % zoom** (1.4.4) at every width in §3.
- Layouts are checked against a **+30 % pseudo-locale**, generated from `en.ts` by a dev-only script and loaded only in prototype builds. `pt-BR` is only ~4 % longer than `en`, which makes it a real check rather than a sizing one.
- The pseudo-locale **never ships**: the freeze list's two locales stand.
- `lang` is correct per locale, and every date and quantity goes through `Intl`.
- Screen readers are verified in **English and `pt-BR`** — pronunciation is what actually breaks.

## 9. Android shell

**The shell owns the insets; CSS does not.** `MainActivity` pads the content view by system bars plus cutout, and by `max(bottom, ime.bottom)` when the keyboard opens. Therefore:

- The SPA declares plain `width=device-width, initial-scale=1` and **must not use `env(safe-area-inset-*)`** or `viewport-fit=cover`.
- Nothing interactive sits under the IME.
- A focused input stays visible when the keyboard opens.
- The 44 × 44 targets of §3 apply inside the shell.

Moving to `viewport-fit=cover` plus CSS safe areas was rejected: it buys nothing the redesign needs, and it would put a Kotlin change inside a criteria ticket.

## 10. Core task scenarios

Five, each run at **360 and 1440**, in **both schemes** and **both locales**, with **touch and keyboard**:

| # | Scenario | Walks |
| --- | --- | --- |
| 1 | What needs my attention today? | Today scan → open the thing that expires |
| 2 | Find it and use it up | tiered search → Quick Consume one **Batch** |
| 3 | Get it in the door | add an **Item** with **Batches**, barcode prefill where camera and network allow |
| 4 | Where is it? | Locations tree → Items filtered to one **Location** |
| 5 | First run on a phone | setup probe → login → Today |

This set is also the literal script the release checklist walks (and this work's one delivery walks in the merge pull request), and the "after" half of each prototype's before/after.

No sixth. Anything these do not reach is still bound by the automated gate; the set exists to make the manual pass repeatable, not to define scope.

## 11. Proof and cadence

Two halves, deliberately different in cost and frequency.

**Gates every pull request** — cheap, mechanical, part of `make check`:

- One `web/src/a11y.test.ts` holding a table of `(name, mount)` cases through a shared `expectAccessible()` helper. One file, not an assertion sprinkled through every view test, so the gate is legible and the ruleset changes in one line.
- The token-pair contrast test of §2, per scheme.
- The motion source sweep of §5.
- The shell's tab-order check: seven focusable stops before `main`, so the first content action is the eighth. It lives with the shell that owns the budget, in `web/src/components/AppShell.test.ts`, and a tenth stop fails the build rather than a review.

**Gates every release** — needs a device and a person, recorded in the release pull request's body rather than blocking feature work:

| Target | Reader |
| --- | --- |
| iOS Safari | VoiceOver |
| Android shell | TalkBack |
| Desktop Chrome | NVDA |
| Desktop Safari | VoiceOver |

The automated gates land on the redesign branch and every slice keeps them green: `web/src/tokenPairs.test.ts` and `web/src/motion.test.ts` arrive with the first slice, `web/src/a11y.test.ts` mounts every named route the router registers — sixteen by the merge, the five auth and settings routes included — and fails when a route is not in its table, and the shell's slice adds the tab-order check. The `pending` map those slices used was a build scaffold rather than an exception, and it retired with its last entry: the delivered tree owes this bar whole, with no route excluded.

## 12. What this hands to the redesign

- The **palette** ships with its token-pair list, passing §2 in both schemes. A colour decision is not finished until its pairs are listed and green. [`docs/adr/0002`](adr/0002-visual-identity.md) is the first palette to arrive that way: its 25 pairs and its state-mark rule are the shape this section expects, and the redesign's first slice makes them a test.
- The **navigation and home** arrive as [`docs/adr/0003`](adr/0003-navigation-and-home.md): three destinations in one order at every width, the attention-first `/` built from two existing reads, and the measured shell budget §4 is checked against — seven focusable stops before `main`, so the theme control has to be one tab stop and the first content action is the eighth.
- The **Items list** arrives as [`docs/adr/0004`](adr/0004-items-discovery.md): one row at every width with every field visible — a semantic table from 1024 px, drawn as block cards below it — rather than a table that hides fields, two controls per row, selection as a mode, one sort control, a location filter behind a disclosure below 1024 px, and the collection in the URL. It is the first screen where §3's no-horizontal-scrolling rule and its target sizes are decided by the presentation rather than by a stylesheet.
- The **list screens' markup** arrives as [`docs/adr/0009`](adr/0009-semantic-tables.md): Items, Locations and Members are one semantic `<table>` each — `<th scope="col">` headers, a `<colgroup>` under `table-layout: fixed` for the wide alignment, and the same table rendered as block cards below 1024 px, where each labelled cell shows its column's label inline; the primary, actions and selection cells omit it because their controls name themselves. It retires the drawn two-grid header and the per-cell visually-hidden labels, and it is the record that says which parts of the table are shared (`DataTable`, `DataTableCell`, `SelectionCell`) and which stay each screen's own (`columns/`).
- The **add, edit and consume workflows** arrive as [`docs/adr/0005`](adr/0005-add-edit-and-quick-consume.md): one page per intent, the first batch saved with the Item, optional fields behind one disclosure, a batch editor inserted into the list, and consume confirmed in the row rather than in a dialog. It is the record that counts activations as well as tab stops.
- The **component strategy** arrives as [`docs/adr/0006`](adr/0006-component-and-icon-strategy.md): one behaviour layer (`@ui-sdk/vue`) behind local typed wrappers, its layer stylesheet and never its palette, Lucide icons, and a table naming what each shared control takes on from §4 and §5 — the dialog's trap and focus return, the alert dialog's Cancel-first answer and accessible name, the select's and combobox's arrow and Escape behaviour, the disclosure's `aria-expanded`, and the toast's polite announcement. A shared control is what makes the focus ring and the Enter/Space behaviour checkable rather than reviewed.
- The **secondary and authentication screens** arrive as [`docs/adr/0007`](adr/0007-secondary-and-authentication-screens.md): three roles for seven screens — management as ADR 0004's row at every width, every form as one page per intent on its own route with sticky actions, and all four auth screens as one frame with no scheme or language switch, because both preferences already apply from storage before the first paint. It is also the record that says which screens were measured at the nine viewport sizes ADRs 0003–0005 use and which at four anchors, so "measured" and "inherited" are not the same word.
- The **delivery and verification** arrive as [`docs/adr/0008`](adr/0008-delivery-and-verification.md): the redesign replaces the SPA in one move on one branch, the gates above land as an instrument in its first slice and cover every route by the merge, the API changes ride with the slice that consumes them, and this section's device matrix is walked once, in the merge pull request, since this work has exactly one delivery. A screenshot-diff visual baseline is not part of it.
- Every **prototype** is judged against §10, at the widths of §3, in the states of §7.
