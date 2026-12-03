---
title: Modern inventory and daily-action UX patterns
summary: "Primary-source patterns for expiry awareness, inventory discovery, Batch editing and Quick Consume on phones and larger screens."
audience: developer
section: Research
specs: []
screens: []
order: 100
---

# Modern inventory and daily-action UX patterns

Research for [#605](https://github.com/marcelorodrigo/freshguard/issues/605), part of [Wayfinder: A fresh, modern daily-use FreshGuard](https://github.com/marcelorodrigo/freshguard/issues/604).

**Access date:** 2026-12-03. **Method:** purposive comparison of first-party product help, product source code, official platform guidance and W3C standards. Product behavior below means *documented behavior*, not a claim that this research independently usability-tested or ranked the products. Grocy source is pinned to the inspected commit. No secondary listicles or uncited UX blogs are used.

## Resolution in brief

The strongest transferable pattern is not “make every table a card.” It is to separate **attention**, **discovery**, and **action** while keeping one domain model:

1. **Attention:** an expiry-focused queue answers “what needs attention?” with Batch-level Item, Location, quantity and absolute expiry. Pantry Check has a separate attention list, while Grocy makes expiry summaries double as filters; both distinguish this job from browsing the whole inventory.[^pantry-expiring][^grocy-stock]
2. **Discovery:** the Items view answers “what do we have?” with Item-level totals and earliest expiry, progressively revealing individual Batches. Todoist explicitly substitutes a list for its desktop-only table on mobile; Apple recommends rows for text and multicolumn tables for comparing attributes.[^todoist-table][^apple-lists]
3. **Action:** Quick Consume starts with search, then exposes an explicit action on a particular Batch. Grocy and Sortly show the value of short stock actions and immediate feedback, but FreshGuard must not copy product-level consumption that obscures which Location/expiry will change.[^grocy-stock][^sortly-quick]
4. **Navigation:** keep frequent destinations persistent, adapting compact navigation to a leading rail/sidebar when space allows rather than putting daily work only behind a hamburger. Sortly documents left navigation on web and bottom tabs on mobile; Android and Apple prescribe the same adaptive principle.[^sortly-nav][^android-adaptive-nav][^apple-nav]
5. **Status and feedback:** color can reinforce expiry, never carry it alone. Use explicit status text plus the real date, and match feedback to severity: contextual loading, calm success, persistent recoverable errors, and confirmation for irreversible deletion.[^w3c-visual][^apple-feedback][^carbon-feedback]

For FreshGuard, mobile should use **stacked, readable summary rows** and larger screens may retain **comparison tables**. Whether those rows are visually cards, divided list items, or another treatment is deliberately unresolved: this document does **not** choose a palette, typography, route names, component library, or final visual direction.

## FreshGuard constraints that change the answer

These are design inputs, not optional background:

- An **Item** has computed total `quantity`, `earliest_expiration` and `batch_count`; a **Batch** owns `location`, `expires_at` and `quantity`. An Item list response does not contain a single Location or its Batches. Therefore an Item total must never be presented as though all units share one Location or expiry. Batches are read inside Item detail in expiry order. ([API resources and Batch endpoints](../api.md#resources), [schema invariants](../schema.md#invariants))
- Consuming decrements **one Batch by one unit**, deleting that Batch when the last unit is consumed; it returns the Item plus either the remaining Batch quantity or `deleted: true`. A race returns `409 /problems/batch-unavailable`. Consumption history is frozen out, so a Grocy-style transaction-history Undo cannot be promised by the current contract. ([consumption endpoint](../api.md#batches), [freeze list](../REWRITE.md#freeze-list))
- Quick Consume uses tiered search: terms shorter than two characters return no results, at most ten Items are returned, and only Items with stock appear. Result Batches have quantity greater than zero and are expiry-ordered. ([Quick Consume API](../api.md#search-quick-consume), [search tiers](../schema.md#search))
- The expiry surfaces are not equivalent to a complete inventory query. Recently expired returns at most five Batches; reminders returns at most fifty Batches inside each Location's own notification window. Items is keyset-paginated and no collection response supplies a total. **Do not derive household-wide badge counts, charts, or “all expired” totals from these capped responses or the current page.** ([Dashboard and reminders](../api.md#dashboard), [collections](../api.md#collections))
- There is no global Batch search page; Batches belong inside their Item. Quick Consume is the existing exception as a task flow, not a license to add a second Batch catalog. ([freeze list](../REWRITE.md#freeze-list))
- The SPA must work in browsers and inside the existing Android WebView. Android is a capability host, not a place for duplicate native inventory screens. English and pt-BR, System/Light/Dark, touch and keyboard all need the same workflows. ([Android host contract](../android.md#why-the-servers-own-origin), [theme decision D31](../REWRITE.md#decision-log))
- Reports, charts, shopping lists, recipes, meal plans, Item photos, expiry prediction, server-side reminders, consumption history and additional theme products are out of scope. A visual or interaction pattern is acceptable only when it improves the existing jobs without importing one of those products. ([freeze list](../REWRITE.md#freeze-list))

## What the product evidence shows

| Product and source type | Documented pattern | Transferable lesson | Do not import |
| --- | --- | --- | --- |
| **Sortly — inventory; official help** | Web uses a left main menu; mobile uses bottom tabs with the remaining areas under Menu. Its Dashboard starts with things needing attention and links to them.[^sortly-nav] Item detail separates Item-wide information from Location-specific stock and permits quantity adjustment from the catalog side panel.[^sortly-item] | Adaptive persistent navigation; attention linked to action; clear Item-versus-stock hierarchy; edit near the list when context can be preserved. | Jobs, restocking, reports, photos, custom fields, transaction reasons and activity history. |
| **Sortly — quick actions and deletion; official help** | A user can choose a stock action and apply it after scanning. “Confirm all updates” is optional; a confirmation identifies the Item before saving, and success feedback follows updates.[^sortly-quick] Item deletion explains that stock at every Location also goes and requires a specifically labelled confirmation; deletion is recoverable through Sortly Trash.[^sortly-delete] | Fast repetition needs target identification, prevention of double submission, and truthful success feedback. Confirmation and immediate action are a tradeoff, not a universal rule. | Scan-to-delete, unlimited quick-action modes, bulk workflows, Trash, or Undo backed by a history FreshGuard does not have. |
| **Grocy — pantry; official source at `9c5de03`** | Stock overview has clickable expired/overdue/due-soon summaries, status/location/group filters, an expiry-ordered table, an absolute date plus relative-time element, and row-level quick Consume. Its mobile CSS collapses secondary links and filters, abbreviates summaries, and retains the data table. Successful Consume refreshes the row/statistics and offers Undo using a returned transaction id.[^grocy-stock] | Status summaries should lead to filtered work; direct stock actions should reconcile the affected row; absolute and relative dates complement each other. | A dense desktop table squeezed onto mobile, icon-only mobile status summaries, “Consume all,” product-level Consume, a journal, recipes, shopping lists, photos, or transaction-history Undo. |
| **Pantry Check — pantry; official user guide** | Its Expiring screen is a dedicated smart list of things needing attention, separate from inventory, with alert categories. Inventory groups products into collapsible categories, sorts by expiry/age, stacks units of the same product, live-filters while typing and expands matching groups.[^pantry-expiring][^pantry-inventory] | Separate the attention queue from discovery; group without losing search; summary rows can represent an Item while detail represents units/Batches. | Estimated dates, “stale” or spoilage inference, age-based expiry progress, photos, shopping, or a consumption timeline. FreshGuard can report stored dates, not predict condition. |
| **Todoist — task/daily action; official help** | Today gathers dated tasks across projects and supports prioritizing or rescheduling to keep the day realistic. Quick Add starts with one task field and reveals more actions as needed. Its table compares task attributes on web/desktop and falls back to List on iOS/Android; mobile swipe actions are configurable shortcuts.[^todoist-today][^todoist-quick-add][^todoist-table][^todoist-swipe] | A focused daily view, progressive form detail, desktop comparison/mobile reading, and optional accelerators are useful patterns. | A task planner, artificial expiry “rescheduling,” calendars, natural-language parsing, or making swipe the only route to Consume/Delete. Editing an expiry must remain a deliberate correction, not a way to clear a queue. |
| **Google Keep — consumer utility; official help** | Creation begins with a single “Take a note” field; labels, colors and pins are layered on afterward, with pinned notes kept at the top for fast access.[^google-keep] | Start capture with the smallest useful input and reveal optional metadata progressively. | A new pinning/favorites product, arbitrary per-record colors, notes, reminders or image-centric masonry. Existing expiry order is a better priority rule than user pinning. |

## Pattern analysis and tradeoffs

### 1. Mobile and desktop navigation

**Evidence.** Apple describes tab bars as navigation between top-level sections, not action toolbars, recommends labels, warns that overflow makes destinations less noticeable, and suggests a sidebar for more complex structures. Sidebars consume more space and are better when it is available.[^apple-nav] Android's adaptive-navigation guidance similarly uses a bottom bar in compact windows and a rail in larger windows, reacting to window size rather than assuming a fixed device type.[^android-adaptive-nav] Sortly and Todoist both expose frequent work differently across compact and larger interfaces.[^sortly-nav][^todoist-table]

**Transferable recommendation.**

- Treat the existing expiry/Dashboard surface, Items and Quick Consume as the primary daily work areas; Locations is inventory setup, while Profile and theme belong to account chrome and Members remains admin-only. This is an information-priority recommendation, not a final route or label decision.
- Keep those primary destinations persistent on compact screens rather than hiding all daily navigation in a drawer. On wide screens, use a leading navigation region with the same destination order and selected state. Keep browser history and deep links intact.
- Base adaptation on available CSS viewport space and actual content fit, not Android detection or user-agent sniffing. The Vue SPA owns this in both browser and WebView; no Kotlin navigation or second frontend is needed.
- Keep repeated navigation order stable. WCAG 2.2 SC 3.2.3 requires repeated navigation mechanisms to retain relative order unless the user initiates a change.[^w3c-navigation]

**Tradeoff.** A persistent compact bar spends vertical space and cannot comfortably hold every destination; a drawer saves space but hides frequent workflows. Resolve this by limiting primary destinations and placing setup/account destinations in a clearly labelled secondary surface—not by adding per-device customizable tabs, which would be another preference product. Apple also cautions against using navigation tabs as actions, so “Add Item” and “Consume” belong in the content/action layer.[^apple-nav]

### 2. Glanceable expiry status

**Evidence.** Pantry Check's attention list is selective rather than a complete catalog; Grocy turns due/expired summaries into filters and renders both date and relative time.[^pantry-expiring][^grocy-stock] Apple reserves badges for critical information so their meaning is not diluted, and both Apple and WCAG require meaning beyond color alone.[^apple-nav][^w3c-visual]

**Transferable recommendation.**

- Preserve two distinct questions: the expiry surface lists **Batches requiring attention**; Items supports **all-Item discovery**, optionally sorted by `earliest_expiration`. Do not collapse them into a supposedly complete “expired” filter over one capped response.
- A reusable expiry presentation should include:
  - an explicit localized status such as **Expired**, **Expires today**, or **Expiring soon**;
  - the canonical absolute `YYYY-MM-DD` value rendered with a localized display and a machine-readable `<time datetime="YYYY-MM-DD">`;
  - a relative phrase only as a supplement (“in 3 days”), never a freshness/condition prediction;
  - adjacent Batch context (Item, Location, quantity) wherever the row represents a Batch.
- “Soon” must retain its source semantics. On a reminders-based expiry surface it is each Location's `expiration_notify_days` window, not a universal seven-day threshold. On an Item row, only “earliest expiration” is known until Item detail is loaded.
- Prefer text and icon/shape redundancy over a red/amber/green row wash. Use color as reinforcement within the existing two-scheme token system, and test both schemes. WCAG 2.2 SC 1.4.1 prohibits color as the only visual means of conveying information.[^w3c-visual]
- Avoid persistent numeric navigation badges until the API can truthfully supply the represented total. “Five recently expired rows” and “up to fifty reminder rows” are not household totals. A small capped attention list is more honest than a fabricated `50+` metric.

**Tradeoff.** Relative dates scan quickly but become ambiguous around locale and midnight; absolute dates are precise but slower to compare. Show both where space permits, prioritize the absolute date on narrow screens, and test date-only behavior against `FRESHGUARD_TZ`. Group headers such as “Expired” and “Upcoming” improve scanning but can imply counts or complete coverage if the endpoint is capped; wording must describe the actual result set.

### 3. Lists/cards versus tables

**Evidence.** Apple finds row-based lists/tables especially suited to text, short row content, and detail disclosure; it reserves multicolumn sortable tables for comparing complex attributes.[^apple-lists] Todoist's table is web/desktop-only and becomes a list on mobile.[^todoist-table] Carbon recommends expansion for supplementary data, but a dedicated page or side panel when expansion becomes cramped; it also keeps row overflow actions persistent on touch devices rather than hover-only.[^carbon-table] Grocy illustrates the opposite risk: its mobile treatment compresses secondary UI but keeps a wide stock table and icon-only status summaries.[^grocy-stock]

**Transferable recommendation.**

- **Items, compact:** a vertical sequence of Item summary rows containing name, computed total quantity, earliest expiry and optionally tags/batch count. The row opens Item detail for Location-specific Batches. Do not display one Location beside the aggregate Item quantity.
- **Expiry and Quick Consume, compact:** Batch summary rows, grouped by Item only when that reduces repetition. Each row keeps Location, expiry and quantity visible; Consume is attached to the Batch, not the Item container.
- **Item detail:** Item metadata remains the parent context and its Batches are progressive detail. On a narrow screen, open the existing detail route; on larger screens, a table or list-detail arrangement can expose more attributes without changing the underlying hierarchy.
- **Wide screens:** retain tables for name/quantity/expiry comparison and sorting. Avoid turning every desktop cell into an independent large card. Optional secondary columns may remain progressive; critical Item/Batch identity and expiry should not disappear at any width.
- Use one data order and action vocabulary across presentations. A responsive layout change must not change which Batch an action targets.

**Tradeoff.** Stacked rows require more vertical scrolling and make cross-row numeric comparison harder; tables are denser but can force horizontal scrolling or hide critical fields. WCAG's reflow criterion has an exception for content genuinely requiring two-dimensional layout, but that is not a reason to make daily phone workflows pan horizontally: WCAG otherwise expects content at 320 CSS pixels without loss of information or function.[^w3c-reflow] The prototype should compare a divided list and lightweight card treatment, not assume that more elevation or rounding is “modern.”

### 4. Progressive disclosure and adding/editing

**Evidence.** Todoist Quick Add begins with the primary field and exposes actions/details as typing proceeds; Google Keep likewise starts with one creation field.[^todoist-quick-add][^google-keep] Carbon allows row expansion for supplementary information but recommends a dedicated page or side panel when content is cramped.[^carbon-table] Sortly preserves catalog context with a side panel while distinguishing Item-wide edits from stock at one Location.[^sortly-item]

**Transferable recommendation.**

- Keep **Add Item** on Items and **Add Batch** inside Item detail; their targets differ, so one global floating “+” on every screen would be ambiguous. Barcode scan/prefill remains an optional accelerator in the Item form, not a replacement for review.
- Lead Batch creation with its three required decisions—Location, expiry and quantity—without adding a natural-language command grammar. Optional Item description, barcode and tags can follow the Item name without hiding required validation or the save action.
- Prefer Item detail for Batch editing on mobile. An accordion is acceptable only if the full Batch form and errors fit without nested scrolling or a focus trap; otherwise it conceals complexity rather than reducing it.
- Keep secondary actions in an overflow menu only after the primary action is visible. Menus must be available on touch and keyboard, not revealed solely by hover or long-press. Apple explicitly warns that context menus are hidden by default and requires their commands to exist in the main interface too.[^apple-context]

**Tradeoff.** Disclosure reduces initial cognitive load but can hide required context and make actions harder to discover. Never hide current quantity/expiry behind a tooltip, and do not require users to open a detail view merely to determine which Batch a Consume button affects.

### 5. Quick actions, especially Quick Consume

**Evidence.** Grocy performs a row action, refreshes the affected data and confirms the result; Sortly shows both immediate and confirmed update modes and uses a success message after movement.[^grocy-stock][^sortly-quick] Todoist offers configurable swipes, while Apple's accessibility guidance requires onscreen alternatives to gestures.[^todoist-swipe][^apple-accessibility] FreshGuard's current contract has a Batch-specific consumption response and a specific conflict for stale stock. ([consumption API](../api.md#batches))

**Transferable recommendation.**

- Preserve the search-first flow: focus search, explain the two-character minimum, run tiered search, and show result Batches in expiry order. Keep the query and results context after success or failure.
- The action target must be unambiguous at the moment of activation: Item name + Location + expiry + current quantity. There is no safe Item-level “Consume” default when several Batches exist, and no “Consume all” in the existing domain.
- Prevent repeat submission while a Consume request is pending. On success, use the actual response to state the remaining quantity or that the Batch was removed, then reconcile the row/list. Do not optimistically claim success before the server accepts it.
- On `batch-unavailable`, keep the search, explain that stock changed, and refresh the affected results. A success toast after a conflicting write would be a correctness bug, not a visual detail.
- A visible button is the baseline. Swipe/long-press may later be evaluated as an optional accelerator for Consume, never as the only path and not as an unconfirmed Delete shortcut.
- Keep the current confirmation-versus-direct-consume choice open for prototype testing. The tradeoff is direct-action speed versus an extra opportunity to check the target. FreshGuard should not add a second confirmation layer, and any direct-action prototype must retain target identification, pending lock and server-confirmed feedback. ([current confirmation flow](../../web/src/views/QuickConsumeView.vue))

**Tradeoff.** Optimistic updates feel instant but can misstate stock in a multi-user household. Server-confirmed updates are slightly slower but match [D3's server-authoritative model](../REWRITE.md#decision-log). Similarly, gestures save a tap but are less discoverable and less accessible than a labelled button.

### 6. Destructive-action safeguards

**Evidence.** Sortly explains the cascade before Item deletion and names the destructive button; its Trash is a separate recovery capability.[^sortly-delete] Apple recommends alerts for uncommon irreversible destruction, concise action-specific button labels, and an explicit Cancel; it also recommends avoiding alerts for common undoable actions.[^apple-alerts] The W3C modal-dialog pattern requires focus containment, Escape to close, focus restoration, and suggests initially focusing the least destructive action for irreversible processes.[^w3c-dialog]

**Transferable recommendation.**

- Keep explicit confirmation for Item/Batch/Member deletion and other irreversible deletes. Name the object and consequence: Item deletion also deletes its Batches; Batch deletion affects one Location/expiry; do not use a generic “Are you sure?” with **Yes/No**.
- Put initial focus on the safe choice for an irreversible confirmation, support Escape, trap focus while open, and restore focus logically after close. The destructive button uses the actual verb (**Delete Item**, **Delete Batch**) and destructive styling as reinforcement.
- A refused Location deletion is different from permission to proceed: show the `location-has-batches` conflict next to that Location and direct the user to its stock. Do not convert the refusal into a successful generic toast.
- Do not advertise **Undo**, **Trash**, consumption reasons, or activity history without a real restoration/history contract. Grocy's Undo and Sortly's Trash work because those products have the backend capability; copying only their toast would be deceptive.[^grocy-stock][^sortly-delete]
- Do not introduce a bulk-delete API or a selection workflow that hides per-row failures. Existing per-row deletion preserves each invariant and names rows that remain. ([API delete rules](../api.md#items), [deviations](../REWRITE.md#deviations))

**Tradeoff.** Confirmation interrupts a deliberate workflow, but [FreshGuard has no soft delete](../schema.md#ddl). Spend that interruption on irreversible deletion, not every routine status message or every Consume attempt. If direct Consume is selected after testing, its safeguard is precise Batch identity and conflict handling—not a false Undo.

### 7. Loading, empty and error feedback

**Evidence.** Carbon distinguishes no-data, user-action and error-management empty states and recommends replacing the missing element with contextual guidance rather than showing a dead end.[^carbon-feedback] It prefers skeletons for progressive/full-screen content, localized indicators for slower actions, and disabling the triggering action to prevent repeats.[^carbon-loading] Its notification guidance puts persistent inline messages near the problem and reserves short toasts for nonmodal feedback, with recovery steps for errors.[^carbon-notifications] Apple similarly matches interruption to significance and recommends status near the related content.[^apple-feedback] WCAG requires status messages to be programmatically determinable without taking focus and input errors to identify the field and describe the problem in text.[^w3c-status]

**Transferable recommendation.** Implement the following as a state matrix for every core prototype, not as a late polish pass:

| State | Required FreshGuard behavior |
| --- | --- |
| Initial loading | Preserve page title and layout geometry with a lightweight list/form placeholder; expose a concise loading status. Avoid multiple full-screen spinners. |
| Mutation pending | Keep the target visible, disable its action to prevent duplicates, and retain entered form/search data. Do not blank Quick Consume back to its initial state. |
| No Items yet | Explain that Items/Batches will appear here and offer one primary **Add Item** action. |
| Nothing expired/expiring | Use a calm “nothing needs attention” message. Do not show an error, a red zero badge, or pressure the user to create stock. |
| No search matches | Keep the query visible, say that no stocked Item matches, and offer clearing/changing the query. On Items, distinguish no matches from a new empty inventory; on Quick Consume, do not suggest consuming an unavailable Batch. |
| Query too short | Show the two-character instruction, not “no results.” |
| Load failure | Show an inline error with **Retry**, preserving query/filter/sort and any still-valid displayed data. Never render a failed load as an empty inventory. |
| Field validation | Localize the API rule token into field-adjacent text, identify the field, and move focus predictably to the first invalid input; do not expose server prose or only a red border. |
| Consume conflict | Keep context, explain that the Batch changed or disappeared, refresh, and provide a route to review current stock. |
| Offline/server unavailable | State that the server cannot be reached and offer Retry. Do not queue an offline Consume or display a success not acknowledged by the server. |
| Routine success | A concise nonmodal status message is sufficient; significant irreversible errors remain visible near the action until addressed/dismissed. |

**Tradeoff.** Skeletons reduce layout shift but are misleading if they invent rows/counts; use neutral shapes with no fake data. Toasts preserve flow but can disappear before recovery is understood; actionable failures belong inline or in a persistent message. Empty-state illustration can add warmth, but decorative images should be hidden from assistive technology and never carry instructions.[^carbon-feedback]

### 8. Accessibility, localization and motion are interaction requirements

- Meet WCAG 2.2's minimum 24×24 CSS-pixel pointer target (or its spacing exception), and use roughly 44×44 CSS pixels as the design goal for primary touch actions; WCAG notes 44×44 as the enhanced threshold, while Apple uses 44×44 points as the default iOS/iPadOS control size.[^w3c-target][^apple-accessibility]
- Every gesture, row click and overflow command needs a keyboard-operable semantic equivalent and visible focus. Avoid a clickable row containing competing nested tab stops; use a real link for Item detail and a separate real button for Consume/Delete.[^w3c-focus]
- Test English and pt-BR with long Item/Location names, plural quantities and relative date phrases. Do not truncate away expiry or the destructive target. Ensure reflow at 320 CSS pixels and at 400% zoom; test 200% text enlargement as well.[^w3c-reflow][^apple-accessibility]
- Respect `prefers-reduced-motion`: remove nonessential drawer/dialog/list movement rather than merely speeding it up. WCAG SC 2.3.3 requires interaction-triggered motion animation to be disableable unless essential, and Apple recommends reducing automatic/repetitive motion when Reduce Motion is active.[^w3c-motion][^apple-accessibility] This closes a known unbuilt FreshGuard detail rather than adding a theme product. ([current deviation](../REWRITE.md#deviations))
- Announce asynchronous success/waiting/no-result status through an appropriate live region without moving focus; avoid chatty repeated announcements on every debounced keystroke.[^w3c-status]
- Verify the actual Android WebView as well as desktop/mobile browsers. Adaptive CSS and semantic HTML are shared; native safe-area/keyboard behavior is tested at the host boundary, not reimplemented as native inventory screens. ([Android contract](../android.md#why-the-servers-own-origin))

## Recommendations for the Wayfinder blueprint

These are interaction requirements to carry into prototypes, ordered by dependency:

1. **Define one adaptive information architecture.** Prioritize expiry attention, Items and Quick Consume; keep Locations/setup and account/admin actions secondary. Preserve destination order, routes, browser history and selected state across compact/wide presentations.
2. **Specify two responsive reading modes, not two frontends.** Item summary rows and Batch summary rows on compact screens; comparison tables and/or list-detail on wide screens. The exact visual container remains open, but the fields and target hierarchy above are required.
3. **Create one truthful expiry-status model.** Absolute date + localized text status + optional relative phrase + Batch context. Never infer spoilage, prediction, global totals, or a single Location for an Item aggregate.
4. **Keep Quick Consume search-led and Batch-specific.** Show target details, prevent duplicate writes, confirm the server result, reconcile quantity/deletion, and recover from conflicts without losing the search. Test the existing confirmation against a carefully safeguarded direct action before changing it.
5. **Progressively disclose detail without hiding the primary job.** Add Item from Items; add/edit Batches within Item detail; keep required Batch fields and validation visible. Use overflow only for secondary commands and never hover-only actions.
6. **Match safeguards to recoverability.** Explicit, object-specific confirmation and safe focus behavior for irreversible deletion; concise server-confirmed feedback for routine Consume; no fake Undo/Trash/history.
7. **Build loading/empty/error states into each prototype.** Include every row of the state matrix, with query preservation and a retry path. “No attention needed,” “no matches,” and “could not load” must be visually and semantically different.
8. **Set measurable accessibility and localization gates.** Keyboard and touch parity, visible focus, redundant status cues, 24-pixel WCAG minimum with a 44-pixel primary-touch goal, 320-pixel reflow/400% zoom, reduced motion, English/pt-BR, both schemes, and Android WebView verification.
9. **Keep API gaps explicit.** Global expiry counts, cross-page status filters, consumption Undo, restore, or a unified all-Batches query are not achievable honestly from the current contract. If a prototype proves one necessary, it needs its own decision and API/schema review; it must not be simulated with capped or current-page data.

### Choices this research deliberately leaves open

- Final palette, type, icon style, spacing, elevation, and whether compact rows are called cards or list items.
- Exact navigation breakpoints and final destination labels/order after prototype fit testing.
- Wide-screen table versus list-detail emphasis, and whether both deserve a user-selectable layout (no new preference is assumed).
- Confirmation versus direct Consume after target-error and task-speed testing.
- Swipe gestures as later accelerators; they are not part of the accessible baseline.
- Any API expansion for totals, filtering, Undo or restore. None is recommended merely to imitate another product.

## Scope guardrails

| In-scope reinterpretation | Out-of-scope imitation |
| --- | --- |
| Responsive navigation, stacked summary rows, wide comparison tables, progressive Item detail | Native Android inventory screens, bundled web assets, a second frontend |
| Stored-date status, Location notification windows, absolute/relative date text | Expiry prediction, spoilage/staleness inference, expiry “rescheduling,” freshness scores |
| Batch-specific Quick Consume and editing with server-confirmed feedback | Consume-all, product-level stock mutation, offline writes, bulk-delete endpoints |
| Search refinement, calm empty states, field-level validation, retry and conflict recovery | Shopping lists, recipes, meal plans, reports, charts, consumption timelines/history |
| Optional use of existing barcode prefill | Photos, scan-to-delete, label printing, continuous scan workflows |
| System/Light/Dark tokenized presentation and reduced motion | Accent pickers, per-record colors, custom/high-contrast theme products |
| Honest capped lists labelled by what they contain | Fabricated totals, page counts, global badges, “all expired” claims from capped endpoints |

## Prototype acceptance checks

A later blueprint/prototype can be judged without waiting for visual taste decisions:

- At 320 CSS pixels, a user can identify every Item/Batch and complete Add Item, Add/Edit Batch and Quick Consume without horizontal page scrolling or a gesture-only action.
- The same flows work by keyboard with visible focus, and dialogs contain/restore focus and close with Escape.
- A Batch action always shows Item + Location + expiry + quantity before activation; a two-Batch Item cannot be mistaken for one undifferentiated stock pile.
- A pending Consume cannot fire twice; success matches the server response; `batch-unavailable` never appears as success and preserves the search.
- Expiry remains understandable in grayscale and with icons hidden; absolute dates and Location notification-window semantics survive locale/timezone boundary tests.
- First use, no matches, no attention needed, failed load, invalid form, stale Batch and offline/server failure are all exercised in English and pt-BR, Light and Dark, and with reduced motion.
- No total, count, Undo, history entry or “all” statement appears unless its API response actually proves it.
- The Android build loads the same SPA and completes the same flows without native duplicates.

## Sources and access context

[^sortly-nav]: Sortly Help Center, [Sortly Overview and Navigation](https://help.sortly.com/sb/sortly-overview), accessed 2026-12-03. Read “Navigation at a glance,” “The main menu on web” and “Navigating on mobile.”

[^sortly-quick]: Sortly Help Center, [Quick Actions on the Sortly Mobile App](https://help.sortly.com/sb/quick-actions-on-the-sortly-mobile-app), accessed 2026-12-03. Read “How Quick Actions work,” “Types of Quick Actions,” “Move stock to a location,” “Scanner settings” and the confirmation/not-found FAQs. The older [Quick Actions article](https://help.sortly.com/quick-actions-on-the-sortly-mobile-app) was also checked for the same immediate-versus-confirm setting.

[^sortly-item]: Sortly Help Center, [What's on the Item Details Page?](https://help.sortly.com/sb/item-details-page), accessed 2026-12-03. Read Item-wide versus Location-specific sections, page actions, catalog side-panel context and mobile details. Also [Update Stock Quantity](https://help.sortly.com/sb/updating-quantities), read “Adjust an item's quantity” and “Adjust more than one stock row.”

[^sortly-delete]: Sortly Help Center, [Delete Items and Stock](https://help.sortly.com/sb/delete-item), accessed 2026-12-03. Read Item-versus-stock deletion, cascade warning, confirmation labels and the separate Trash/Restore capability.

[^grocy-stock]: Grocy official source, commit [`9c5de03ff3a9dbbc010f11a58a1ea088d93004f1`](https://github.com/grocy/grocy/commit/9c5de03ff3a9dbbc010f11a58a1ea088d93004f1), inspected 2026-12-03. Read [`views/stockoverview.blade.php`](https://github.com/grocy/grocy/blob/9c5de03ff3a9dbbc010f11a58a1ea088d93004f1/views/stockoverview.blade.php) (status filters, responsive controls, table columns, quick actions and date rendering) and [`public/viewjs/stockoverview.js`](https://github.com/grocy/grocy/blob/9c5de03ff3a9dbbc010f11a58a1ea088d93004f1/public/viewjs/stockoverview.js) (summary filtering, Consume response, Undo link, row/statistics refresh and mobile summary text). The [official README](https://github.com/grocy/grocy/blob/9c5de03ff3a9dbbc010f11a58a1ea088d93004f1/README.md) establishes this as the project's web frontend and documents its responsive PWA; no community fork was used.

[^pantry-expiring]: Pantry Check official User Guide, [Expiring Screen](https://pantrycheck.com/kb/expiring-screen/), accessed 2026-12-03. Read “Overview” and “Alert Categories.” Used as first-party evidence of the product's model; predictions are excluded from FreshGuard.

[^pantry-inventory]: Pantry Check official User Guide, [Inventory Screen](https://pantrycheck.com/kb/inventory-screen/), accessed 2026-12-03. Read “Overview,” “Categories,” “Product Items,” “Search Mode” and “Edit Mode.” The [Item Details Screen](https://pantrycheck.com/kb/item-details-screen/) was checked for the inventory/product split and Finish/Spoil/Delete distinctions.

[^todoist-today]: Todoist official Help, [Plan your day with the Today view](https://www.todoist.com/help/todoist/get-started/plan-your-day-with-the-today-view-UVUXaiSs), page last updated 2026-11-27, accessed 2026-12-03. Read the Today scope, prioritization, rescheduling and Today best-practice sections.

[^todoist-quick-add]: Todoist official Help, [Use Task Quick Add in Todoist](https://www.todoist.com/help/todoist/features/use-task-quick-add-in-todoist-va4Lhpzz), page last updated 2026-11-23, accessed 2026-12-03. Read “Use Quick Add” and “Add a description,” including progressive task actions and platform-specific entry.

[^todoist-table]: Todoist official Help, [Use the table layout in Todoist](https://www.todoist.com/help/todoist/features/use-the-table-layout-in-todoist-WHCRjI3af), page last updated 2026-11-20, accessed 2026-12-03. Read the table rationale, web/desktop availability and explicit iOS/Android List fallback. [Use the list layout](https://www.todoist.com/help/todoist/features/use-the-list-layout-in-todoist-AMAhHMVRH) was also checked.

[^todoist-swipe]: Todoist official Help, [How to change your swipe actions](https://www.todoist.com/help/todoist/features/how-to-change-your-swipe-actions-D5DQOQz6), page last updated 2026-08-24, accessed 2026-12-03. Read supported iOS/Android actions and the alternative long-press/menu routes.

[^google-keep]: Google Keep official Help, [How to use Google Keep](https://support.google.com/keep/answer/2888240?hl=en), accessed 2026-12-03 with the Computer instructions selected; read “Step 1: Create a note.” Also [Organize your notes](https://support.google.com/keep/answer/6191044?hl=en), read labels/color/pin behavior and “Pin important notes.”

[^apple-nav]: Apple Human Interface Guidelines, official Markdown representations of [Tab bars](https://developer.apple.com/design/human-interface-guidelines/tab-bars.md) and [Sidebars](https://developer.apple.com/design/human-interface-guidelines/sidebars.md), accessed 2026-12-03. Read top-level navigation, labels, overflow, badges, adaptive tab/sidebar and space tradeoffs.

[^android-adaptive-nav]: Android Developers, [Build adaptive navigation](https://developer.android.com/develop/ui/compose/layouts/adaptive/build-adaptive-navigation), accessed 2026-12-03. Read the opening compact-bottom-bar/expanded-rail guidance and runtime window-size changes. [Use window size classes](https://developer.android.com/develop/ui/compose/layouts/adaptive/use-window-size-classes) was read for viewport-based—not device-type—adaptation. The Compose API itself is not recommended for FreshGuard.

[^apple-lists]: Apple Human Interface Guidelines, [Lists and tables](https://developer.apple.com/design/human-interface-guidelines/lists-and-tables.md), official Markdown representation accessed 2026-12-03. Read best practices, succinct row content, detail disclosure, multicolumn comparison and macOS sorting.

[^carbon-table]: Carbon Design System, [Data table guidelines](https://www.carbondesignsystem.com/building-blocks/core/components/data-table/guidelines), accessed 2026-12-03 after the official redirect from the legacy component URL. Read “Expandable,” “Placement,” “Inline actions,” “Overflow menu,” “Loading” and mobile/touch hover behavior.

[^apple-context]: Apple Human Interface Guidelines, [Context menus](https://developer.apple.com/design/human-interface-guidelines/context-menus.md) and [Search fields](https://developer.apple.com/design/human-interface-guidelines/search-fields.md), official Markdown representations accessed 2026-12-03. Read hidden-by-default discoverability, main-interface alternatives, immediate search, relevant results, scope and inline-search placement.

[^apple-accessibility]: Apple Human Interface Guidelines, [Accessibility](https://developer.apple.com/design/human-interface-guidelines/accessibility.md), official Markdown representation accessed 2026-12-03. Read larger text, color redundancy/contrast, control sizes, alternatives to gestures and Reduce Motion guidance.

[^apple-alerts]: Apple Human Interface Guidelines, [Alerts](https://developer.apple.com/design/human-interface-guidelines/alerts.md), official Markdown representation accessed 2026-12-03. Read interruption, irreversible-versus-undoable actions, specific button labels, Cancel and safe/default-focus guidance.

[^apple-feedback]: Apple Human Interface Guidelines, [Feedback](https://developer.apple.com/design/human-interface-guidelines/feedback.md), official Markdown representation accessed 2026-12-03. Read severity-matched feedback, contextual status, accessible alternatives, completion confirmation and actionable failure.

[^carbon-feedback]: Carbon Design System, [Empty states](https://www.carbondesignsystem.com/building-blocks/core/patterns/empty-states), accessed 2026-12-03 after the official redirect. Read anatomy, no-data/user-action/error types, replacing missing content, next steps and decorative-image accessibility.

[^carbon-loading]: Carbon Design System, [Loading guidelines](https://www.carbondesignsystem.com/building-blocks/core/components/loading/guidelines), accessed 2026-12-03 after the official redirect. Read skeleton preference, local/full-page placement, expected waits, status labels and prevention of repeated actions.

[^carbon-notifications]: Carbon Design System, [Notification guidelines](https://www.carbondesignsystem.com/building-blocks/core/components/notification/guidelines), accessed 2026-12-03 after the official redirect. Read variant selection, concise content, mandatory error next steps, inline persistence, toast dismissal and actionable-notification behavior.

[^w3c-visual]: W3C WAI, [Understanding WCAG 2.2 SC 1.4.1: Use of Color](https://www.w3.org/WAI/WCAG22/Understanding/use-of-color.html), accessed 2026-12-03. Read the Success Criterion and Intent: color cannot be the only visual means of conveying information.

[^w3c-navigation]: W3C WAI, [Understanding WCAG 2.2 SC 3.2.3: Consistent Navigation](https://www.w3.org/WAI/WCAG22/Understanding/consistent-navigation.html), accessed 2026-12-03. Read the relative-order requirement and its treatment of inserted/removed items.

[^w3c-reflow]: W3C WAI, [Understanding WCAG 2.2 SC 1.4.10: Reflow](https://www.w3.org/WAI/WCAG22/Understanding/reflow.html), accessed 2026-12-03. Read the 320-CSS-pixel/400% zoom requirement, two-dimensional-layout exception and responsive single-column guidance.

[^w3c-target]: W3C WAI, [Understanding WCAG 2.2 SC 2.5.8: Target Size (Minimum)](https://www.w3.org/WAI/WCAG22/Understanding/target-size-minimum.html), accessed 2026-12-03. Read the 24×24 CSS-pixel AA threshold, spacing exception, touch intent and the note identifying 44×44 as the enhanced threshold. The 44-pixel recommendation here is a design goal, not misrepresented as the AA minimum.

[^w3c-dialog]: W3C WAI, [ARIA Authoring Practices Guide: Modal Dialog Pattern](https://www.w3.org/WAI/ARIA/apg/patterns/dialog-modal/), accessed 2026-12-03. Read keyboard interaction, initial focus, least-destructive-action guidance, Escape, focus restoration and `aria-modal` behavior.

[^w3c-status]: W3C WAI, [Understanding WCAG 2.2 SC 4.1.3: Status Messages](https://www.w3.org/WAI/WCAG22/Understanding/status-messages.html) and [Understanding SC 3.3.1: Error Identification](https://www.w3.org/WAI/WCAG22/Understanding/error-identification.html), accessed 2026-12-03. Read non-focus status announcements, search/loading examples, live-region caution, field identification and text error descriptions.

[^w3c-focus]: W3C WAI, [Understanding WCAG 2.2 SC 2.4.7: Focus Visible](https://www.w3.org/WAI/WCAG22/Understanding/focus-visible.html), accessed 2026-12-03. Read keyboard-operable UI and persistent visible-focus requirements.

[^w3c-motion]: W3C WAI, [Understanding WCAG 2.2 SC 2.3.3: Animation from Interactions](https://www.w3.org/WAI/WCAG22/Understanding/animation-from-interactions.html), accessed 2026-12-03. Read the disablement requirement, vestibular rationale and nonessential-motion examples.
