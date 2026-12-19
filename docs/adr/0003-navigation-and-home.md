# ADR 0003 — An attention-first Home and a three-destination adaptive shell

- **Status:** accepted. The screens and routes below land with the first redesigned screen; this document is what that implementation is held to, and the numbers it quotes are the prototypes' measurements.
- **Date:** 2026-12-04
- **Baseline:** three navigation models prototyped for [#609](https://github.com/marcelorodrigo/freshguard/issues/609) — the shell that ships today, and two candidates built on the *Grass on Chalk* tokens of [ADR 0002](0002-visual-identity.md) — the patterns in [Research modern inventory and daily-action UX](https://github.com/marcelorodrigo/freshguard/issues/605), and the bar in [`docs/ux-criteria.md`](../ux-criteria.md).

## Context

The SPA has twelve routes, and the signed-in shell is one of them: a fixed sidebar from 1024 px, a hamburger drawer below that, and a header carrying the theme switch and the account menu. The five signed-in destinations are Dashboard, Quick Consume, Items and Locations, plus Users for admins; Profile lives in the account menu. Signing in lands on `/items`, and an unknown path redirects there too.

That landing is itself a recorded decision: the deviation table says *"Sign-in and setup land on `/items`, not the dashboard"* because "the dashboard is empty most days". The dashboard it describes shows one thing — up to five expired batches — so on a household with a healthy fridge it is a congratulation screen. The premise is about the screen, not about the job: what the household opens the app to ask is *what needs attention today*, and the product's own promise is to show "what is about to go off before it does".

#605 had already separated the three questions: **attention** (which Batch needs action), **discovery** (what do we have), **action** (use one up). Its navigation guidance was concrete: keep the frequent destinations persistent on compact screens rather than behind a hamburger, adapt by available width rather than by device, keep repeated navigation in a stable order (WCAG 2.2 SC 3.2.3), limit the primary destinations, and keep **actions out of the tab bar** — Apple's rule, and the reason a global "＋" is wrong here: Add Item and Add Batch have different targets, and a `+` on every screen does not say which one it means.

#607 then made the choice measurable rather than a matter of taste. The bar pins the widths (320–1440, portrait and landscape), 44 px touch targets, and the rule that shaped this decision: **the screen's primary action is reachable within 8 Tab presses from load**, with the first Tab stop a skip link. A design that buries Quick Consume behind a nav, a filter and a menu fails that count, and a reviewer can count it.

Three renders were built on one stylesheet — same tokens, same copy, same actions, same states:

- **Current** — the shell that ships (a drawer below 1024 px, five destinations, the `/items` landing) carrying the same screens and actions as the candidates.
- **Item-first** — the same three-destination adaptive shell, but the home is the Items list and the attention screen sits behind a Dashboard destination.
- **Attention-first** — the home is Today (expired, then expiring soon, then the next batch to use); Items is a destination.

The two candidates deliberately share their shell, so the variable between them is exactly what the signed-in home is and where attention lives; the current render is the before/after for the drawer itself.

## Decision

1. **The signed-in home is Today, at `/`.** It answers "what needs attention" in that order: **Expired** batches first, then **Expiring soon** grouped by day. Items stays at `/items` and answers "what do we have"; Quick Consume stays at `/quick-consume` and answers "use one up". The three are different jobs with different screens, and the home is the first of them.

2. **Sign-in, setup, an unknown path and every fallback land on `/`.** A validated `?redirect=` deep link still wins (the existing `safeRedirect`), and the four places that name `/items` as a destination today all move: `DEFAULT_DESTINATION`, the redirect away from the setup screen once signed in, the redirect after a forced password change, and the non-admin gate on `/users`. The `/items` landing, the catch-all→`/items` redirect and the deviation that recorded them are rewritten in the pull request that implements this.

3. **Three destinations, one order, at every width:** **Today**, **Items**, **Locations**. Below 768 px they are a fixed bottom bar (56 px rows, 44 px targets); from 768 px they are a 232 px leading sidebar with the same labels and the same order. No drawer, no hamburger, no rail, and no "More" menu. The order never changes with width, which is what keeps SC 3.2.3 honest.

4. **Actions are not destinations, and both daily actions sit on both primary screens.** *Find & consume* is the primary action on Today and a secondary one on Items; *Add item* is primary on Items and secondary on Today, which is where its empty state leads. Quick Consume stays a screen and keeps its route; every Batch row on Today and in Item detail carries a Consume action of its own. **Members** (admin-only), **Profile**, language and sign-out live in the header account menu — an admin section is not a daily destination, and moving it there costs the one tap a wide-screen sidebar used to save. No numeric badges anywhere: the endpoints behind attention and reminders are capped, so a number would be a claim the API cannot support (#605).

5. **Home's content model is fixed.**
   - **Expired**: up to five batches from `GET /api/dashboard/recently-expired`, the most recently expired first. A batch expiring today is not expired and does not appear here.
   - **Expiring soon**: `GET /api/reminders`, clipped to the same **seven-day horizon the reminder digest writes** (`DIGEST_DAYS`), grouped **Today**, **Tomorrow**, then the weekday and date. The screen and the notification then agree on what "soon" means, and clipping is the client's decision rather than a redefinition of a location's window.
   - **Every row is a Batch** and names Item (linked to its detail), Location, quantity, a status **word**, the absolute date as `<time datetime>` and the state mark of ADR 0002. No relative phrase without its date, no Item-level total presented as stock, and no "all expired" claim.
   - **Consume** is per Batch; the confirmation-versus-direct choice stays with [#611](https://github.com/marcelorodrigo/freshguard/issues/611), and the target identity (Item, Location, date, quantity) is present before activation either way.

6. **The three states are part of the model.** *Loading*: neutral skeleton rows with a status line, never invented data, and the screen's actions stay available. *Empty*: "Nothing needs attention", one calm sentence naming the seven-day horizon, Find & consume, and Add item — no error styling, no red zero. *Error*: an inline alert with Retry and the still-valid actions preserved; the failed load is never rendered as an empty inventory.

7. **The shell's DOM order is the budget.** Skip link → banner → destinations → main. The first action inside main is the **8th** stop at 360 px and the 8th at 1440 px, and the skip link takes it to the **3rd keypress**. The theme switch must be **one tab stop** — the same three segments (D31) as a radiogroup with a roving tabindex — because the three `aria-pressed` buttons in the header today cost two extra stops and put the unassisted sequence at the 10th; a budget met only by skipping the header hides its own cost. The destinations precede `main` in the DOM while the compact bar sits at the bottom of the screen, so focus reaches the bar before the content; the alternative, `main` before the bar, puts the three destinations behind a whole page for a keyboard user at 1440. The skip link is what makes the content first for anyone who wants it, and it is the first Tab stop. The selected destination carries `aria-current="page"`; colour is never the only signal. Targets are 44 px in the bar and in the sidebar.

8. **Deep links survive; the home has no query state.** The paths keep their meaning — `/items`, `/items/:id`, `/quick-consume`, `/locations`, `/users`, `/profile` — and Today is derived from its two reads, so `/` carries no parameters and a stale path lands on it. The **collection state of `/items` is not in the URL today** (search, sort and the keyset cursor live in the component), so this decision promises nothing there; binding it to `q`, `sort` and `cursor` is [#610](https://github.com/marcelorodrigo/freshguard/issues/610)'s, which also owns the Android digest's `items?sort=earliest_expiration&dir=asc` link — the SPA ignores that query today, and this decision neither relies on it nor breaks it.

9. **Home adds no endpoint and no count — it corrects one order.** It composes two existing reads. One ordering answers the wrong question: `GET /api/dashboard/recently-expired` returns the five **oldest** expiries, so a batch that expired yesterday can be pushed out of the answer by one that expired three weeks ago. Changing the query's leading key to `expires_at DESC` (the `id` tiebreak stays) makes the list "the five most recently expired", which is what an attention list needs. It touches one query, `docs/api.md`, `docs/openapi.yaml` and the handler test, and it lands with the Home implementation — it is the one API contract change this decision requires, and it is not made in a prototyping ticket.

## The route map

| Path | Screen | Navigation | Notes |
| --- | --- | --- | --- |
| `/` | Today | destination 1 | The signed-in home; no query state. |
| `/items` | Items | destination 2 | Discovery; its search, sort and cursor are component state today. |
| `/items/new` | New Item | action on Today and Items | Not in the shell, not a destination. |
| `/items/:id` | Item (edit) | row of Today / Items | Batches travel with the item. |
| `/quick-consume` | Quick Consume | action on Today, Items and every Batch row | `?search=` stays; deep-linkable. |
| `/locations` | Locations | destination 3 | Management; the filtered-Items link is #610's (see below). |
| `/users` | Members | account menu, admin only | Non-admin → `/`. |
| `/profile` | Profile | account menu | Unchanged. |
| `/change-password` | Change password | auth gate | Unchanged; still the first screen for `must_reset`. |
| `/setup`, `/login`, `/password-reset/:token` | — | none | Public; no destinations. |
| anything else | Today | — | The catch-all now redirects to `/`. |

## What the prototypes measured

Every page was rendered at **320×800, 360×800, 390×844, 568×320, 640×360, 768×1024, 844×390, 1024×768 and 1440×900** in light/en — the §3 widths, each in portrait and landscape where the orientation is not a desktop's — and at 360×800 and 1440×900 in the other three scheme/locale combinations. That is **481 screenshots** over the three models' screens (home in its data, empty, loading and error states, Items, Item, Quick Consume, Add Item, Locations, Members, the Dashboard the item-first model keeps, and the current shell's drawer open and closed), measured in Chrome for tab order, page overflow and target size.

The 320 px floor forced the compact header. The drawer model — the same chrome with a hamburger added — overflows **38 px on every screen in both locales** at 320, because the hamburger, the brand, the theme switch and the account are one control too many at 44 px; both candidates fit, with an avatar-only account button and an icon-only switch below 480 px. That is a layout constraint on the header, not on Home.

| Check | Current | Item-first | Attention-first |
| --- | --- | --- | --- |
| Horizontal page scroll across the nine sizes, both locales | 38 px at 320 | none | none |
| Touch targets under 44 px | none | none | none |
| Destinations in the shell | 5 | 3 | 3 |
| Tab stops from load to the first content action (360 / 1440) | 6 / 10 | 8 / 8 | 8 / 8 |
| Same, through the skip link | 3 keys | 3 keys | 3 keys |
| Tab stops to the first attention row's Consume, on the screen that shows it | 9 / 13 | 11 / 11 | 11 / 11 |
| Tab stops from load to Add's Save on the form | 11 / 15 | 13 / 13 | 13 / 13 |

The current shell scores *better* on the raw 360 px tab count precisely because the drawer hides its destinations: five links cost nothing until the menu is opened. The budget counts presses to content, not the cost of finding a destination, which is why the drawer's price shows up in taps instead:

**Taps from the signed-in home**, one tap being one activation, on the home's own width class:

| Action | Current (360 / 1440) | Item-first | Attention-first |
| --- | --- | --- | --- |
| See what needs attention (ux-criteria §10.1) | 2 / 1 | 1 | **0** |
| Find & consume (2) | 2 / 1 | 1 | 1 |
| Add an item (3) | 1 / 1 | 1 | 1 |
| Go to Locations (4) | 2 / 1 | 1 | 1 |
| Reach Members (admin) | 2 / 1 | 2 | 2 |

The candidates tie on every action except attention, which is the home in one model and a destination in the other. That is the whole decision: attention-first dominates item-first on the question the household opens the app with, and costs nothing elsewhere. The only place the redesign adds a tap to the shell it replaces is Members on a wide screen — the account menu instead of the sidebar — which is the deliberate price of not putting an admin section in the daily navigation.

The prototypes changed four things before the decision was written:

- **Both actions on both screens.** The first attention-first draft carried Find & consume only, leaving Add a tap away on Items. Adding Add to Today's header removed the only cost the item-first model could claim.
- **The theme control.** Three `aria-pressed` buttons are three tab stops. As a radiogroup it is one, and the first content action lands on the 8th stop instead of the 10th. This is a constraint on [#612](https://github.com/marcelorodrigo/freshguard/issues/612), not a styling note.
- **The error state.** The first draft dropped the actions when the reads failed, leaving a dead screen; the alert now sits under the same header, with Retry beside a still-working Find & consume.
- **The caption.** "Inside each location's reminder window, next seven days" is the honest description of the expiring set and it stays; "Expiring in the next 7 days" quietly redefines a location's window.

## Rejected

| Option | Why not |
| --- | --- |
| Item-first home (Items at `/`, attention as a destination) | It costs the daily question a tap and hides it entirely at 1440: the home is a search field and a six-column table while two batches have expired and two expire today. It also duplicates the attention surface — a strip on Items either repeats the Dashboard or becomes a link that says nothing. |
| Keeping the drawer | Measured: every destination costs a tap at 360, the selected state is hidden, and the hamburger is one control too many for the 320 px floor once its targets are 44 px. |
| Four destinations, with Quick Consume in the bar | A two-word label does not fit a compact cell at 320 px without truncation, and the bar stops being a map of the product's questions. Consume is a job with a target, so it lives on the rows it consumes and as one labelled action. |
| An attention strip on the Items home | With capped endpoints it cannot carry counts, so it is either the same list again or a link that says nothing; the household already has a home that says nothing about its expired stock. |
| A "More" menu in the bar | Three destinations fit; a fourth surface for Members, Profile and language duplicates the account menu that already exists in the header. |
| Numeric badges on Today | `recently-expired` caps at five and reminders at fifty inside per-location windows. A badge would have to invent a total (#605). |
| A global "＋" for Add | It cannot say whether it adds an Item or a Batch, and Add Batch belongs to an Item's context. Research rejected it on exactly this ambiguity. |
| Landing on `/items` while Today exists | The old deviation was reasoned from a dashboard that was empty most days. Today answers both ends of the expiry window; when it is empty it says so and hands over the next job. |
| Retiring Quick Consume as a screen and keeping only row actions | Search-led consume is how you find something whose location you do not know. The screen stays; only its place in navigation changes. |

## Consequences

- `DashboardView` becomes `TodayView` at `/` (route name `today`); `AppShell` loses the drawer, its overlay, the hamburger and `navOpen`; the navigation list becomes data with three entries and one order; the sidebar begins at 768 px rather than 1024 px, which is a visible change on tablets; and the compact header becomes the avatar-only, icon-only shell the 320 px floor demands.
- The deviation row *"Sign-in and setup land on `/items`"* is rewritten in the implementing pull request, and so is the Dashboard row in `README.md`'s screen table.
- **The freeze list's batch line is narrowed, not slipped.** It currently reads "a batch search page; batches are only visible inside their item", which the shipped Dashboard and Quick Consume already contradict. Home is a third *attention* surface, not a batch catalog: there is still no batch collection, no batch search page, and a row acts on the Batch it names. `docs/REWRITE.md`'s freeze list now says so.
- Two API-side changes are prerequisites, both recorded here rather than smuggled into a screen: the `recently-expired` ordering (one query plus its document, OpenAPI and handler test), and a decision on `GET /api/items?location=…` — without it, **Locations cannot link to the Items filtered to that location**, so scenario 4's second half is [#610](https://github.com/marcelorodrigo/freshguard/issues/610)'s to resolve and an API change to schedule, not something Home fakes.
- [#610](https://github.com/marcelorodrigo/freshguard/issues/610) inherits Items (rows versus table, search, sort, paging, the location gap, URL-bound collection state) and the row-to-item link; the Batch rows on Home are specified here and are not re-designed there.
- [#611](https://github.com/marcelorodrigo/freshguard/issues/611) inherits the flows and the budget arithmetic: content starts at the 8th stop, so a form's primary action must be the **6th control in main** to stay within 8 keypresses through the skip link. Progressive disclosure is how that is paid for, not a shorter shell.
- [#612](https://github.com/marcelorodrigo/freshguard/issues/612) inherits one hard requirement (the three scheme segments are one tab stop) and one soft one (the skip link and `aria-current` belong to the shared shell, not to per-screen work).
- [#613](https://github.com/marcelorodrigo/freshguard/issues/613) inherits the shell for Locations, Members, Profile and the four auth screens; Members is an account-menu destination, and the auth screens keep no destinations at all.
- The Android shell is untouched: the same origin, the same WebView routes, the same digest link, and insets stay the shell's job.
- No bundle, binary or memory consequence: this decision adds no dependency and no endpoint.

## Evidence

The three models were built as static pages on one shared stylesheet, generated from one script, and rendered through Chrome's DevTools Protocol, so layout, tab order and screenshots came from the same engine. The comparison and its numbers went into the ticket; the screenshots are working-tree artefacts beside the prototypes, which are decision aids and are not committed, and the tables above are what survives them.

The measurement is reproducible from the rules rather than from the artefacts: the chosen shell carries exactly seven focusable stops before `main` (skip link, brand, theme radiogroup, account menu, three destinations), the first action in `main` is therefore the 8th, and the skip link is what makes it the 3rd keypress. The 8-tab budget is a rule today, not yet a test — §11's pull-request gates are the axe sweep, the token pairs and the motion sweep — so the shell's own pull request is where a tab-order check joins that list, and from then a tenth stop fails the build rather than a review.

## Amendment — Today dashboard (D39)

The grouping half of decisions 1 and 5 is amended by [D39](../REWRITE.md): Today still orders expired rows first then soon by date, but groups them into one panel per location instead of day sections, and adds three urgency filter tiles (Expired, Today, Next 7 days) as screen state. The location panel heading names the location for sighted users and each row carries it for assistive tech; long names wrap freely. Read counts at an API cap are lower bounds marked `+`; the all-empty state reads "Nothing needs attention, everything is fresh!", while a filter with no rows uses neutral copy. The two reads, the seven-day horizon, the required status word beside its mark, the in-row confirm (with the row body visible and focus returned on Cancel/Escape) and the three states stand unchanged. The prototype variants live on `prototype/today-dashboard`.
