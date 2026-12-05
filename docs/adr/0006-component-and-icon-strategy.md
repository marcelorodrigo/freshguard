# ADR 0006 — One component layer, one icon set

- **Status:** accepted. The two dialogs are migrated in the same change; every other shared control moves as the screen that owns it is rebuilt, and this document is what those screens are held to.
- **Date:** 2026-12-05
- **Baseline:** the SPA of the Go rewrite — Vue 3.5, Vite 8, Tailwind 4, strict TypeScript, Vitest and jsdom — measured against [`docs/ux-criteria.md`](../ux-criteria.md). [Research Vue primitives and icons for the redesign](https://github.com/marcelorodrigo/freshguard/issues/606) and [Research ui-sdk against Reka UI and the redesign bar](https://github.com/marcelorodrigo/freshguard/issues/617) supply the measurements; [Choose the component and icon strategy](https://github.com/marcelorodrigo/freshguard/issues/612) is the decision.

## Context

D13 described `web/src/components/ui` as shadcn-vue-style SFCs "on `reka-ui` primitives", and nothing in the tree matched it: the components are hand-written, `reka-ui` was never installed, and `ModalDialog` wraps the native `<dialog>` while `TagInput` owns an ARIA-flavoured suggestion list itself. Two research tickets measured the field:

- **#606** compared accessible primitives and icons and recommended selective **Reka UI** with **`@lucide/vue`**: the recommended Reka surface measured **54,884 bytes gzip** with 9 direct dependencies, against Headless UI's 35,959 (a Vue release from September 2024, no tags input) and Ark UI's 74,315 with 69 direct dependencies.
- **#616** installed `@ui-sdk/vue` and `@ui-sdk/core` `0.1.0-beta.24` for evaluation, with the `AGENTS.md` note and the `ui-sdk` skill.
- **#617** measured ui-sdk with the same method — **100,045 bytes gzip** for Menu + Popover + Combobox-with-chips, **110,171** with Dialog and Select — and found a beta line in its third week, no tags input, and an optional stylesheet whose palette is keyed to the operating system. It recommended against adoption on those grounds.

The project owner decided otherwise: ui-sdk is the standard for this project, adopted for what it models rather than for its byte count. This record is the answer to "then exactly how", because "adopt the SDK" is not yet an instruction an implementation can follow. It also fixes what the research left open — a wrapper surface, an icon set, the styling basis, and what each shared control owes §4 and §5.

The bar these controls are measured against is [`docs/ux-criteria.md`](../ux-criteria.md): WCAG 2.2 AA by axe over a pinned ruleset, the declared token-pair contrast list, 44 px targets with a 24 px floor and no horizontal scrolling at nine widths, focus containment and return for overlays, Escape closing them, and motion behind `motion-safe:`.

## Decision

1. **`@ui-sdk/vue` is the only component and behaviour layer.** It supplies keyboard navigation, focus, dismissal, the ARIA those need, and the parts a screen composes. Reka UI is not installed; neither is any other primitive library. The rejected list is not a preference: two behaviour layers is two standards for one focus ring, and the enforcing test rejects a second one by name.
2. **Every part is used through a local typed SFC in `web/src/components`.** Views never import `@ui-sdk/vue` directly, never import `@ui-sdk/core/internal/*`, and never receive a primitive's whole prop surface. The wrapper keeps FreshGuard's props, events and slots, which is what lets a beta API change land in one file and what keeps the nine existing dialog call sites unchanged.
3. **Tailwind on the semantic tokens is the whole visual system, and the SDK's palette is never imported.** `@ui-sdk/core/layer.css` — the layer order and the rules server-rendered markup needs before hydration — is imported above `tailwindcss`; `@ui-sdk/core/web.css` is banned. Its 13 colour variables are `light-dark()` values keyed to `prefers-color-scheme`, which cannot follow D31's `.dark` class, and importing it would paint colours the §2 token pairs never measured. Parts are styled from `data-slot` and state attributes (`data-open`, `data-highlighted`, `data-disabled`, `data-starting-style`, `data-ending-style`) with token utilities.
4. **The parts are posed by us, because preflight removes the browser's centring.** A popover's user-agent style positions it with `inset: 0; margin: auto`; Tailwind's preflight sets `* { margin: 0 }`, so a dialog content or a select list declares its own placement once, in its wrapper (`fixed inset-0 m-auto`, `max-h-[calc(100dvh-2rem)]`, a width). That is the concrete price of omitting `web.css`, and it is paid once per popup wrapper rather than per screen: the two dialogs share `web/src/components/dialogChrome.ts`, so the shell cannot drift between them.
5. **`@lucide/vue` is the icon set**, with static named imports (`import { Plus } from '@lucide/vue'`), the retired `lucide-vue-next` name banned, and icons drawn from `currentColor` so a token colours them. An icon-only button carries its translated `aria-label` on the button; the SVG stays `aria-hidden`. The brand mark stays hand-written.
6. **One control, one owner.** A stateful control is a wrapper; plain HTML stays plain where there is no interaction to own — headings, paragraphs, links, the skip link, the plain submit and cancel buttons. The line is behaviour, not markup: a `<div role="menu">`, `<ul role="listbox">`, `<div role="dialog">` or a hand-rolled radiogroup is the bug the SDK exists to remove.
7. **`@ui-sdk/vue`, `@ui-sdk/core` and `@lucide/vue` are pinned exactly**, and every bump is its own `deps:` commit that reruns `make check`, `make budgets`, `make audit` and the wrapper tests. A caret over a prerelease resolves to the next prerelease, and #617 recorded four beta numbers that were published and withdrawn; an exact pin is what makes that a decision instead of a surprise.
8. **The agent bridge is deferred.** `createAgent()` and WebMCP are not wired into the SPA. The API already owns every mutation behind the session cookie, no task scenario needs an agent, and the bridge would ship an automation surface to every household. It returns as its own decision when a consumer exists — with an `allow` policy, its own tests and a security note — and the components do not change when it does.

### Wrapper surface

| Wrapper | Built on | Replaces | Owes §4 / §5 |
| --- | --- | --- | --- |
| `ModalDialog` | `Dialog` + `DialogContent` + `DialogBackdrop` | native `<dialog>` shell | focus into the panel, trap, Escape, return to the invoker; enter/exit only under `motion-safe:` |
| `ConfirmDialog` | `AlertDialog`, named by `AlertDialogTitle` | its own `<h2>` with no accessible name | focus starts on Cancel, an outside press does not dismiss, Escape answers cancel |
| `Select` | `Select` | every native `<select>`: sort, both Item filters, batch Location | `aria-expanded` on the trigger, Arrow/Home/End/Enter/Escape in the list, the chosen option announced |
| `TagInput` | `Combobox multiple` + `ComboboxChips` | the hand-written suggestion `<ul>` | Arrow/Enter/Escape, option highlighted through `aria-activedescendant`, chips removable and named; **the SDK's rules stop there**: comma or Enter creates, duplicates merge case-insensitively, eight suggestions |
| `ItemSearch` | `Combobox` + the Async Options utility | the tiered-search input and its result list | Escape restores the query, stale results cancelled, no single-key global shortcut |
| `AccountMenu` | `Menu` | the `<details>` account panel | Enter/Space opens, Arrow moves, Escape closes and returns focus, `aria-haspopup` |
| `Disclosure` | `Collapsible` | `<details>` filters and the Add/Edit disclosure | `aria-expanded` + `aria-controls`, Enter/Space; height transition only under `motion-safe:` |
| `ToastHost` | `Toast` | the hand-maintained live region | `aria-live="polite"` stays the announcement path; opacity only, so reduced motion keeps the feedback |
| form field | `Field` + `FieldLabel` + its error part | per-screen `aria-invalid` / `aria-describedby` wiring | every field named, its error programmatically associated, the first invalid field focused on submit |

`Pagination` is **not** adopted: ADR 0004 fixed Previous and Next over a keyset cursor, and the SDK's component is for numbered pages. `Button` is not adopted either — the plain `<button>` has no behaviour to own, and its busy state is screen copy.

### What the measurements cost

The two research records keep the numbers; this is what the decision does with them.

- **Bundle.** 100,045 → 110,171 bytes gzip for the full surface, against Reka's 54,884 → 65,235 and a native dialog at zero. Accepted, and made visible rather than hidden: the SPA is embedded in the binary, so `make size`, `make rss`, `make cold` and `make budgets` answer for it at build time. Icons are tree-shaken — 26 named Lucide icons measured 3,750 bytes gzip.
- **A beta line.** Accepted with the exposure contained: exact pins, one primitive library, and everything through a wrapper, so an upstream API change is a one-file edit. #617's four withdrawn versions are why a caret is refused.
- **No tags input.** The SDK's `TokenInput` is a token editor with trigger menus, and `Combobox multiple` leaves comma-to-add and de-duplication to the wrapper. Those rules, and the eight-suggestion cap, stay ours — ADR 0005 §11 fixed them and they keep their tests.
- **The palette.** Refused, as above; §2's pair list stays exhaustive over what is painted because nothing else paints.
- **The accessibility proof.** Unchanged: nothing upstream claims WCAG 2.2 AA, so §1–§5 are proven on our side, by the axe table, the token pairs and the motion sweep — and the WebKit half by hand in the release checklist, since the SDK's Vue axe run is Chromium only.

## What the first migration changed, and what it did not

`ModalDialog` and `ConfirmDialog` are rebuilt on `Dialog` and `AlertDialog` with their props, slots and events intact, so no view moved. `ConfirmDialog` now names its dialog from the question it asks and starts focus on Cancel instead of on the page's first field — a test asserts where focus lands, rather than trusting the default — which closes the gap #606 and #617 both reported. The close control is the first Lucide import, so the icon dependency has a consumer from the start. `ModalDialog` keeps the only `<dialog>`-specific thing the app relied on — the `open` prop as the truth, with a dismissal asking the owner to close — through `Dialog`'s controlled `open` and `open-change`.

Three things landed with it because the record is worth nothing if nothing checks it: `web/src/test/setup.ts` holds the jsdom stubs the SDK's testing kit documents (`showPopover`, `getAnimations`, `ResizeObserver` and the rest), `web/src/uiSdk.test.ts` fails on a second primitive library in either dependency group, an unpinned one of the three packages, the SDK palette, a hand-written composite role, or the retired icon package name, and `web/src/style.css` declares the ui-sdk layer above Tailwind.

Every other screen keeps its hand-written control until the ticket that rebuilds that screen, because those screens are already being rewritten by ADR 0003, 0004 and 0005 — writing their menus and selects twice would be work with no reader.

## Rejected

| Option | Why not |
| --- | --- |
| Reka UI, or Ark UI | #606's recommendation, measured cheaper. Not adopted: the project's standard is ui-sdk, and two behaviour layers means two answers to one focus ring. Kept as the fallback should the exit conditions fire. |
| Expanding the hand-written composites | The menu, combobox and dialog focus machinery is precisely the part agents get wrong, which is why D13 existed. |
| Importing `@ui-sdk/core/web.css` and overriding it | Its palette is OS-keyed against D31's class; overriding 13 colours, the radius, the shadows, the focus ring, the link underline and the icons is a second design system carried in our stylesheet, and every painted colour it kept would be invisible to §2's pair list. |
| Native `<dialog>` and `<select>` `because they work` | They do, and they cannot supply the combobox and menu behaviour the redesign needs. One layer for all of it is the point. |
| `createAgent()` / WebMCP now | An automation surface with no consumer, on a beta API, in an app whose writes are already one cookie-protected origin. Deferred with conditions, not forgotten. |
| Iconify with runtime icon loading, or Heroicons | A self-hosted app must not depend on an icon CDN, and Heroicons has no advantage once Lucide is the set the SDK's docs compose with. |
| A caret on the beta packages | `beta.11`, `beta.15`, `beta.21` and `beta.22` are absent from npm; a caret over a prerelease is a version nobody chose. |

## Consequences

- **Screens.** Every new or rebuilt screen composes wrappers, not primitives. Sites to migrate, in the order their tickets land: `AppShell`'s account `<details>` and its drawer, `TagInput`, the Items toolbar's sort and filters, the Quick Consume search, the batch Location select, and `ToastHost`.
- **Documentation.** D13 is rewritten in [`docs/REWRITE.md`](../REWRITE.md), the two deviations that said "no icon set is installed" and "native select because no combobox exists" are retired, [`docs/ux-criteria.md`](../ux-criteria.md) §12 points here, and `AGENTS.md` carries the rule instead of an evaluation note. The `ui-sdk` skill stays committed and is now the working instruction.
- **Testing.** Two kinds: wrapper tests through Vue Test Utils and jsdom for what we wired — the props, the emitted events, the labels, the pass-through — and the SDK's own tests for what it owns. Popup placement, top-layer layering, focus movement and the software keyboard are checked in a real browser and, for the shell, on a device; jsdom cannot paint or focus.
