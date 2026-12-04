# ADR 0003 — An attention-first Home and a three-destination adaptive shell

- **Status:** accepted. The screens and routes below land with the first redesigned screen; this document is what that implementation is held to, and the numbers it quotes are the prototype's measurements, not estimates.
- **Date:** 2026-12-04
- **Baseline:** the two navigation models prototyped for [#609](https://github.com/marcelorodrigo/freshguard/issues/609) on one shared shell, built on the *Grass on Chalk* tokens of [ADR 0002](0002-visual-identity.md); the patterns in [Research modern inventory and daily-action UX](https://github.com/marcelorodrigo/freshguard/issues/605); the bar in [`docs/ux-criteria.md`](../ux-criteria.md).

## Context

The SPA has twelve routes, and the signed-in shell is one of them: a fixed sidebar from 1024 px, a hamburger drawer below that, and a header carrying the theme switch and the account menu. The five signed-in destinations are Dashboard, Quick Consume, Items and Locations plus Users for admins; Profile lives in the account menu. Signing in lands on `/items`, and an unknown path redirects there too.

That landing is itself a recorded decision: the deviation table says *"Sign-in and setup land on `/items`, not the dashboard"* because "the dashboard is empty most days". The dashboard it describes shows one thing — up to five expired batches — so on a household with a healthy fridge it is a congratulation screen. The premise is about the screen, not about the job: what the household opens the app to ask is *what needs attention today*, and the product's own promise is to show "what is about to go off before it does".

#605 had already separated the three questions: **attention** (which Batch needs action), **discovery** (what do we have), **action** (use one up). Its navigation guidance was concrete: keep the frequent destinations persistent on compact screens rather than behind a hamburger, adapt by available width rather than device, keep repeated navigation in a stable order (WCAG 2.2 SC 3.2.3), limit the primary destinations, and keep **actions out of the tab bar** — Apple's rule, and the reason a global "＋" is wrong here: Add Item and Add Batch have different targets, and a `+` on every screen does not say which one it means.

#607 then made the choice measurable rather than a matter of taste. The bar pins the widths (320–1440), 44 px touch targets, and the rule that decided the shape of this decision: **the screen's primary action is reachable within 8 Tab presses from load**, with the first Tab stop a skip link. A design that buries Quick Consume behind a nav, a filter and a menu fails that count, and a reviewer can count it.

The two models were prototyped on one shell — same tokens, same three destinations, same account menu, same actions, same states — so the only variable was what the signed-in home is and where attention lives:

- **Item-first** — home is the Items list; the same attention screen sits behind a Dashboard destination.
- **Attention-first** — home is Today (expired, then expiring soon); Items is a destination.

## Decision

1. **The signed-in home is Today, at `/`.** It answers "what needs attention" in that order: **Expired** batches first, then **Expiring soon** grouped by day. Items stays at `/items` and answers "what do we have"; Quick Consume stays at `/quick-consume` and answers "use one up". The three are different jobs with different screens, and the home is the first of them.

2. **Sign-in, setup and an unknown path land on `/`.** A validated `?redirect=` deep link still wins (the existing `safeRedirect`), a non-admin opening `/users` is sent to `/` rather than `/items`, and the `/items` landing plus the catch-all→`/items` redirect retire. The deviation that recorded the old landing is rewritten in the same pull request that implements this.

3. **Three destinations, one order, at every width:** **Today**, **Items**, **Locations**. Below 768 px they are a fixed bottom bar (56 px rows, 44 px targets); from 768 px they are a 232 px leading sidebar with the same labels and the same order. No drawer, no hamburger, no rail, and no "More" menu. The order never changes with width, which is what keeps SC 3.2.3 honest.

4. **Actions are not destinations.** *Add item* is the primary action on Items (and the offered action in its empty state); *Find & consume* is the primary action on Today, and every Batch row on Today and in Item detail carries a Consume action of its own. **Members** (admin-only), **Profile**, language and sign-out move into the header account menu, which already holds Profile — an admin section is not a daily destination. No numeric badges anywhere: the endpoints behind attention and reminders are capped, so a number would be a claim the API cannot support (#605, "avoid persistent numeric navigation badges").

5. **Home's content model is fixed.**
   - **Expired**: up to five batches from `GET /api/dashboard/recently-expired`, the most recently expired first. A batch expiring today is not expired and does not appear here.
   - **Expiring soon**: `GET /api/reminders`, clipped to the same **seven-day horizon the reminder digest writes** (`DIGEST_DAYS`), grouped **Today**, **Tomorrow**, then the weekday and date. The screen and the notification then agree on what "soon" means, and clipping is the client's decision rather than a redefinition of a location's window.
   - **Every row is a Batch** and names Item (linked to its detail), Location, quantity, a status **word**, the absolute date as `<time datetime>` and the state mark of ADR 0002. No relative phrase without its date, no Item-level total presented as stock, and no "all expired" claim.
   - **Consume** is per Batch, and the confirmation-versus-direct choice stays with [#611](https://github.com/marcelorodrigo/freshguard/issues/611); the target identity (Item, Location, date, quantity) is present before activation either way.

6. **The three states are part of the model.** *Loading*: neutral skeleton rows with a status line, never invented data, and the screen's primary action stays available. *Empty*: "Nothing needs attention", one calm sentence naming the seven-day horizon, the Find & consume action and a secondary Add item — no error styling, no red zero. *Error*: an inline alert with Retry, the still-valid action preserved, and the failed load never rendered as an empty inventory.

7. **The shell's DOM order is the budget.** Skip link → banner → destinations → main. The first action inside main is the **8th** stop at 360 px and the 8th at 1440 px, and the skip link takes it to the **3rd keypress**. The theme switch must therefore be **one tab stop** — a radiogroup with a roving tabindex — because the three `aria-pressed` buttons in the header today cost two extra stops and put the unassisted sequence at the 10th; a budget that is only met by skipping the header hides its own cost. The selected destination carries `aria-current="page"`; colour is never the only signal. Targets are 44 px in the bar and the sidebar.

8. **Deep links survive; the home has no query state.** `/items?sort=…&cursor=…`, `/items/:id`, `/quick-consume?search=…`, `/locations`, `/users`, `/profile` keep their paths and their behaviour. Today is derived from the two reads, so `/` carries no parameters and a stale link lands on it. The Android digest's `items?sort=earliest_expiration&dir=asc` link keeps working unchanged — a notification is about batches, so it keeps pointing at the Items screen rather than being re-bound to Home.

9. **Home adds no endpoint and no count.** It composes two existing reads. One ordering is wrong for the job and is corrected before the screen lands: `GET /api/dashboard/recently-expired` returns the five **oldest** expiries today, so a batch that expired yesterday can be pushed out of the answer by one that expired three weeks ago. Changing `ORDER BY expires_at ASC` to `DESC` makes the list "the five most recently expired", which is what an attention list needs; the change touches one query, `docs/api.md`, `docs/openapi.yaml` and the handler test, and lands with the Home implementation rather than as an unrelated API change.

## The route map

| Path | Screen | Navigation | Notes |
| --- | --- | --- | --- |
| `/` | Today | destination 1 | The signed-in home; no query state. |
| `/items` | Items | destination 2 | Discovery; `q`, `sort`, `cursor` stay in the URL. |
| `/items/new` | New Item | action on Items | Not in the shell, not a destination. |
| `/items/:id` | Item (edit) | row of Today / Items | Batches travel with the item. |
| `/quick-consume` | Quick Consume | action on Today and on every Batch row | `?search=` stays; deep-linkable. |
| `/locations` | Locations | destination 3 | Management; the filtered-Items link is [#610](https://github.com/marcelorodrigo/freshguard/issues/610)'s (see below). |
| `/users` | Members | account menu, admin only | Non-admin → `/`. |
| `/profile` | Profile | account menu | Unchanged. |
| `/change-password` | Change password | auth gate | Unchanged; still the first screen for `must_reset`. |
| `/setup`, `/login`, `/password-reset/:token` | — | none | Public; no destinations. |
| anything else | Today | — | The catch-all now redirects to `/`. |

## What the prototypes measured

Both models were rendered on the same shell at **320, 360, 768, 1024 and 1440**, in **light and dark**, in **en and pt-BR**: 210 screenshots over ten screens per model — home in its loading, empty, error and data states, Items, Item, Quick Consume, Add Item, Locations, Members, plus the Dashboard only the item-first model has — and every page measured in Chrome for tab order, overflow and target size.

| Check | Item-first | Attention-first |
| --- | --- | --- |
| Horizontal page scroll at 320–1440, both locales | none | none |
| Touch targets under 44 px | none | none |
| Destinations in the shell | 3 | 3 |
| Tab stops from load to the first content action (360 / 1440) | 8 / 8 | 8 / 8 |
| Same, through the skip link | 3 keys | 3 keys |
| Tab stops to the first attention row's Consume, on the screen that shows it | 10 — on Dashboard, one tap from home | 10 — on Today, the home |
| Tab stops from load to Add's Save on the form | 13 | 13 |

The tab counts include the chrome every screen carries: skip link, brand, theme switch (one stop), account menu, three destinations. Locale does not change a tab order; overflow and target sizes were checked in both locales. That is also why the theme control has to be a radiogroup: as three buttons the unassisted sequence reaches the first content action at the 10th stop, while the skip link still delivers it in 3 keys. One stop keeps both readings inside 8.

**Taps from the signed-in home**, one tap being one activation:

| Scenario (ux-criteria §10) | Item-first | Attention-first |
| --- | --- | --- |
| 1. What needs my attention? | 1 (Dashboard) + 1 to open an item | **0** to see it, 1 to open |
| 2. Find it and use it up | 1 (Find & consume) + search + 1 | 1 (Find & consume), or 1 on a row already on screen |
| 3. Get it in the door | **1** (Add on home) | 2 (Items, then Add) |
| 4. Where is it? | 1 (Locations) | 1 (Locations) |
| 5. First run on a phone | setup → login → Items empty → Add = 1 | setup → login → Today empty → Add = 1 |

The comparison is one tap wide in each direction, and the prototypes made the difference plain: at 1440 the item-first home is a search field and a six-column table while two batches have expired and two expire today — the screen says nothing about them. The attention-first home is the same two sections at 360 and at 1440. The cost is the extra tap to Add, and the empty state is where it is paid back: a household with nothing expiring is one tap from Add *and* one tap from Find & consume.

What the prototypes changed before the decision was written down:

- **The theme control.** Three `aria-pressed` buttons are three tab stops. As a radiogroup it is one, and the first content action lands on the 8th stop instead of the 10th. This is a constraint on [#612](https://github.com/marcelorodrigo/freshguard/issues/612), not a styling note.
- **The error state.** The first draft dropped the primary action when the reads failed, leaving a dead screen; the alert now sits under the same header, with Retry beside a still-working Find & consume.
- **The compact header.** The brand, three labelled theme buttons and a full account name do not fit 320 px — the page overflowed 37 px. An avatar-only account button below 480 px and an icon-only theme switch fix it; the 320 px reflow floor is a layout constraint on the header, not on Home.
- **The caption.** "Inside each location's reminder window, next seven days" is the honest description of the expiring set and it stays; the prototypes rejected "Expiring in the next 7 days", which quietly redefines a location's window.

## Rejected

| Option | Why not |
| --- | --- |
| Item-first home (Items at `/`, attention as a second destination) | It costs the daily question a tap and hides it entirely at 1440; the home then carries no trace of two expired and two expiring-today batches. It also duplicates the attention surface: a strip on Items either repeats the dashboard or becomes a link that says nothing. |
| Keeping the hamburger drawer below 1024 px | Every destination — including attention — costs a tap to open, and the drawer hides the selected state. #605's evidence and both platform guidelines point the other way; the prototype's bottom bar is one tap for everything. |
| Four destinations, with Quick Consume in the bar | A two-word label does not fit a compact cell at 320 px without truncation, and the bar stops being a map of the product's questions. Consume is a job with a target, so it lives on the rows it consumes and as one labelled action. |
| An attention strip on the Items home | With capped endpoints it cannot carry counts, so it is either the same list again or a link that says nothing; the household already has a home that says nothing about its expired stock. |
| A "More" menu in the bar | Three destinations fit; a fourth surface for Members, Profile and language duplicates the account menu that already exists in the header. |
| Numeric badges on Today | `recently-expired` caps at five and reminders at fifty inside per-location windows. A badge would have to invent a total (`#605`). |
| A global "＋" for Add | It cannot say whether it adds an Item or a Batch, and Add Batch belongs to an Item's context. Research rejected it on exactly this ambiguity. |
| Landing on `/items` while Today exists | The old deviation was reasoned from a dashboard that was empty most days. Today answers both ends of the expiry window; when it is empty it says so and hands over the next job. |
| Retiring Quick Consume as a screen and keeping only row actions | Search-led consume is how you find something whose location you do not know. The screen stays; only its place in navigation changes. |

## Consequences

- `DashboardView` becomes `TodayView` at `/` (route name `today`); the drawer, its overlay, the hamburger and the `navOpen` state leave `AppShell`; the navigation list becomes data with three entries and one order. The sidebar begins at 768 px rather than 1024 px, which is a visible change on tablets.
- The deviation row *"Sign-in and setup land on `/items`"* is rewritten in the implementing pull request, and so is the dashboard row in `README.md`'s screen table.
- Two API-side changes are prerequisites, both recorded here rather than smuggled into a screen: the `recently-expired` ordering (one query plus its document, OpenAPI and handler test), and a decision on `GET /api/items?location=…` — without it, **Locations cannot link to the Items filtered to that location**, so scenario 4's second half is [#610](https://github.com/marcelorodrigo/freshguard/issues/610)'s to resolve and an API change to schedule, not something Home fakes.
- [#610](https://github.com/marcelorodrigo/freshguard/issues/610) inherits Items (rows versus table, search, sort, paging, the location gap) and the row-to-item link; the Batch rows on Home are already specified here and are not re-designed there.
- [#611](https://github.com/marcelorodrigo/freshguard/issues/611) inherits the flows, and the budget arithmetic: content starts at the 8th stop, so a form's primary action must be the **6th control in main** to stay within 8 keypresses through the skip link. Progressive disclosure is how that is paid for, not a shorter shell.
- [#612](https://github.com/marcelorodrigo/freshguard/issues/612) inherits one hard requirement (the theme switch is one tab stop, so the unassisted sequence stays at 8) and one soft one (the skip link and `aria-current` are part of the shared shell, not per-screen work).
- [#613](https://github.com/marcelorodrigo/freshguard/issues/613) inherits the shell for Locations, Members, Profile and the four auth screens; Members is an account-menu destination, and the auth screens keep no destinations at all.
- The Android shell is untouched: the same origin, the same WebView routes, the same digest link, and insets stay the shell's job.
- No bundle, binary or memory consequence: this decision adds no dependency and no endpoint.

## Evidence

The two models were built as static pages on one shared stylesheet, generated from one script, and rendered through Chrome's DevTools Protocol so that layout, the tab order and the screenshots came from the same engine. The screenshots and the comparison went into the ticket; the prototypes are decision aids and are not kept, and the tables above are what survives them.

The measurement is reproducible from the rules rather than from the artefacts: the shell carries exactly seven focusable stops before `main` (skip link, brand, theme radiogroup, account menu, three destinations), the first action in `main` is therefore the 8th, and the skip link is what makes it the 3rd keypress. When the shell lands, §4 of [`docs/ux-criteria.md`](../ux-criteria.md) becomes the test that holds these counts, and a tenth stop is a failing test rather than a review comment.
