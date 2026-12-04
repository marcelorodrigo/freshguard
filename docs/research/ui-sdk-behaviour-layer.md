# ui-sdk as FreshGuard's component and behaviour layer

- **Issue:** [#617](https://github.com/marcelorodrigo/freshguard/issues/617), research for the redesign; compares with the Reka UI recommendation in [#606](https://github.com/marcelorodrigo/freshguard/issues/606) (`docs/research/vue-primitives-and-icons.md` on `research/vue-primitives-icons`)
- **Research date:** 2026-12-04 (UTC). Package versions are a dated snapshot: `@ui-sdk/vue@0.1.0-beta.24`, `@ui-sdk/core@0.1.0-beta.24` (published 2026-12-03), `reka-ui@2.12.0` (2026-11-27).
- **Status:** resolved; research only. No dependency, source file or lockfile in the repository was changed. All measurements were made in a scratch directory outside the repository.

## Recommendation in brief

**Do not adopt `@ui-sdk/vue` as FreshGuard's component and behaviour layer now. Keep the Reka UI plan from #606** (Reka behind local typed wrappers for menus, popovers, comboboxes and tags; native `<dialog>` and small native `<select>` kept).

ui-sdk is technically serious. Its behaviour model is documented in depth, it has zero runtime dependencies, and its Tree, Tabs and Combobox-with-chips cover real FreshGuard needs. Four facts decide against it at this stage:

1. **It is 1.7 to 1.8 times heavier than Reka on the same surfaces.** The surface that matches #606's broad set costs 110,171 bytes gzip against Reka's 65,235 (#606). The recommended composite set costs 100,045 against Reka's 54,884. A Dialog alone costs 55,557 bytes gzip, where FreshGuard's native `<dialog>` costs nothing.
2. **It is a 0.1.0-beta line in its third week.** Twenty beta versions were published in 22 days (2026-11-12 to 2026-12-03), four version numbers are absent from npm (`beta.11`, `beta.15`, `beta.21`, `beta.22`), and the README says "the framework, APIs, documentation, and behavior may change before general availability". Behaviour changes ship as patch-level changelog entries. The repository is 5½ weeks old, and 979 of its 1,111 commits (88 %) come from one account.
3. **It has no tags input, and its styling defaults would fight FreshGuard's tokens.** Its `TokenInput` is a rich-text prompt editor with trigger characters, not a chips field. Its Combobox with `multiple`, chips and `ComboboxCreate` covers most of `TagInput`, but comma-to-add and trim/case-insensitive de-duplication are not documented and remain wrapper work. `@ui-sdk/core/web.css` sets `color-scheme: light dark` and `light-dark()` tokens at `:root`, which follows the operating system, not FreshGuard's `.dark` class (D31). It must be left out.
4. **Its accessibility claims are stronger than their published evidence for FreshGuard's bar.** The docs describe focus and ARIA behaviour per component, and the upstream repository has axe and screen-reader specs. But nothing published states WCAG 2.2 AA, touch-target sizing is absent, the Vue Playwright project runs only in Chromium, and the `checkPattern` testing kit has no pattern for a tags input. FreshGuard's own gate (`docs/ux-criteria.md` §1–§5, §11) would have to prove all of it.

Reka's advantages on the same evidence: a stable 2.x line with five stable releases between 2026-08-10 and 2026-11-27, a published `3.0.0-alpha` that FreshGuard can wall off, nine direct runtime dependencies that are declared and measured, a native `TagsInput`, and the lower bundle.

**Named risks if ui-sdk were adopted anyway:** beta API churn across a lockstep `vue` + `core` pair; behaviour change in patch releases; a single-maintainer project; a bundle near 110 KB gzip for dialog, menu, popover, combobox and select; a Vue-only browser test gap (no WebKit, which is what iOS Safari runs); and agent-bridge code (`createAgent`, WebMCP) reaching product builds.

**Revisit when** ui-sdk reaches a stable release with a written breaking-change policy, or a Reka gap appears that a FreshGuard wrapper cannot close.

---

## Part I — Sourced findings

### 1. What FreshGuard needs (the bar)

From [`docs/ux-criteria.md`](../ux-criteria.md) and [D13/D31 in `docs/REWRITE.md`](../REWRITE.md):

- WCAG 2.2 AA, checked with axe tags `wcag2a wcag2aa wcag21a wcag21aa wcag22aa` (§1); token-pair contrast (§2).
- Touch targets ≥ 44 × 44 for rows and primary actions, 24 × 24 floor (§3); Android shell owns insets (§9).
- Offline dialogs trap focus and return it to the invoker; ESC closes overlays; primary action within 8 Tabs; Enter and Space activate rows (§4).
- `motion-safe:` on any transform transition; opacity and colour exempt; no `scroll-behavior: smooth` (§5).
- Styling through semantic tokens in `web/src/style.css`; no raw palette, no `dark:` variant (`AGENTS.md`).
- Scheme follows the `.dark` class set by a blocking head script (D31).

### 2. Package facts

| Fact | ui-sdk (`@ui-sdk/vue` + `@ui-sdk/core`, `0.1.0-beta.24`) | Reka UI (`reka-ui@2.12.0`) |
| --- | --- | --- |
| Licence | Apache-2.0 (both) | MIT |
| Direct runtime dependencies | **0** (`dependencies` absent in both manifests) | **9** (`@floating-ui/vue`, `@internationalized/date`, `@internationalized/number`, `@tanstack/vue-virtual`, `@vueuse/core`, `@vueuse/shared`, `aria-hidden`, `defu`, `ohash`) |
| Peer dependencies | `vue >=3.5`; `@ui-sdk/core ^0.1.0-beta.24`; optional `nuxt`, `@nuxt/kit`, `@nuxt/schema` | `vue >=3.5.22` |
| `sideEffects` | `false` in vue; `["*.css"]` in core | not compared |
| Entry points | one entry per component (71 exports in `@ui-sdk/vue`, one per component) | one package, named parts |
| Published versions | 20 betas, 2026-11-12 → 2026-12-03; `beta.11/15/21/22` absent from the registry | stable line `2.10.2` (2026-08-10) → `2.12.0` (2026-11-27); `3.0.0-alpha.0` (2026-11-05) |

Sources: [npm registry, `@ui-sdk/vue`](https://registry.npmjs.org/@ui-sdk/vue), [npm registry, `@ui-sdk/core`](https://registry.npmjs.org/@ui-sdk/core), [`reka-ui` registry](https://registry.npmjs.org/reka-ui), manifests in the published tarballs (`npm pack @ui-sdk/vue@0.1.0-beta.24`, `npm pack @ui-sdk/core@0.1.0-beta.24`), and [#606's package table](https://github.com/marcelorodrigo/freshguard/blob/research/vue-primitives-icons/docs/research/vue-primitives-and-icons.md).

The `@ui-sdk/vue` package ships no stylesheet of its own; `@ui-sdk/core` ships `dist/web.css` (87,266 bytes raw, 12,663 gzip) and `dist/layer.css` (563 bytes). The first is optional, and its `--ui-*` variables are the second token vocabulary FreshGuard would have to neutralise.

### 3. Accessibility: what is documented, what is tested

**Documented behaviour (per component, in the published docs):**

- The Dialog page says the content "opens in the top layer, traps focus and makes the page inert", returns focus to the trigger by default, and lets `initial-focus` and `final-focus` change that. Icon-only close buttons need a name ([Dialog](https://ui-sdk.dev/docs/vue/components/dialog)). Popup focus rules are in the [popups guide](https://ui-sdk.dev/docs/vue/popups), where a touch open leaves the on-screen keyboard closed unless `initialFocus` is set.
- Combobox follows the [APG combobox with list autocomplete](https://www.w3.org/WAI/ARIA/apg/patterns/combobox/examples/combobox-autocomplete-list/), keeps DOM focus in the input with `aria-activedescendant`, and documents Arrow, Enter, Escape (close, then restore the label) and Backspace-removes-last-chip. Multiple mode uses `ComboboxChips`, `ComboboxChip` and `ComboboxChipRemove` ([Combobox](https://ui-sdk.dev/docs/vue/components/combobox)).
- Tree has one tab stop and documents Up/Down, Right/Left expand and enter, Home/End, `*`, and checkbox items. This suits FreshGuard's Locations tree ([Tree](https://ui-sdk.dev/docs/vue/components/tree)).
- Tabs follow the APG tabs pattern with `tablist` and `tabpanel` labelling; `default-value` is needed for server-rendered panels-first layouts ([Tabs](https://ui-sdk.dev/docs/vue/components/tabs)).
- Menu follows the menu pattern with roving focus and documented submenu keys; `presentation="auto"` turns it into a sheet on small touch screens and is opt-in ([Menu](https://ui-sdk.dev/docs/vue/components/menu), [popups](https://ui-sdk.dev/docs/vue/popups)).
- Reduced motion: the core checks `prefers-reduced-motion` in its platform layer, and the docs describe reduced-motion behaviour for Drawer, Carousel, Scroll Area, Tooltip, Toast and Navigation Menu. Core source: `dist/foundation/platform/platform.js`, `prefersReducedMotion()`.
- The core documents a testing kit: `checkPattern(root, pattern)` in `@ui-sdk/core/testing`, with patterns for `dialog`, `alertdialog`, `combobox`, `menu`, `menubar`, `tabs`, `listbox`, `tree`, `radio-group`, `toolbar`, `disclosure`, `accordion`, `slider`, `switch` and `checkbox` (`dist/testing/check-pattern.js`). It has no pattern for a tags or token input, and `grid` was dropped from it in the commit `docs(core): drop grid from the patterns checkPattern supports` (vercel-labs/ui, 2026-11-07).

**Upstream evidence (repository, not the npm package):**

- `ACCESSIBILITY.md` is 11 lines. It says components follow the APG "where there is one" and points to `checkPattern`. It does not name WCAG 2.2, AA, or a target size ([vercel-labs/ui `ACCESSIBILITY.md`](https://github.com/vercel-labs/ui/blob/main/ACCESSIBILITY.md)).
- `tests/package.json` depends on `@axe-core/playwright`. There are 41 `*.a11y.spec.ts` files, including `dialog`, `popover`, `menu`, `combobox`, `select`, `tabs`, `tree`, `token-input` (as `token-input.spec.ts`, no a11y file), and the upstream `vue` project in `tests/playwright.config.ts` runs the specs on Chromium. The dialog spec's axe calls use default rules, with only `region`, `landmark-one-main` and `page-has-heading-one` disabled. I did not run that suite.
- `reduced-motion` appears in 9 spec files. Target size and contrast-by-token are not tested by name.
- Browser coverage: the `vue` project is `browserName: "chromium"`. WebKit and Firefox run only for the `web` (custom element) build. FreshGuard's iOS Safari and Android WebView targets are therefore not covered for Vue by upstream.

**FreshGuard-owned gaps even with ui-sdk:** `ConfirmDialog` still needs its title named (`aria-labelledby`), touch targets are not sized by ui-sdk, focus rings are not provided once `web.css` is omitted (the docs' example adds `:focus-visible` by hand), and the tags-input behaviours (trim, case-insensitive de-duplication, eight suggestions, comma to add) are not documented anywhere in ui-sdk.

### 4. Styling through tokens

- Parts are unstyled and expose `data-slot`, state attributes (`data-pressed`, `data-disabled`, `data-highlighted`) and CSS variables. Classes are static strings, which fits Tailwind; the docs also show CSS Modules ([Styling and Animation](https://ui-sdk.dev/docs/vue/styling-and-animation)).
- `web.css` is optional. Without it, a Dialog's browser popover border and padding are already removed by `layer.css`; Menu, Select, Combobox and Date Picker content keep their browser border, padding and background, so FreshGuard must style those itself.
- **Conflict with D31.** `web.css` sets `color-scheme: light dark` and `--ui-background: light-dark(...)` on `:root`. `light-dark()` follows the OS through `prefers-color-scheme`, not the `.dark` class, so the in-app Light/Dark switch would not reach these variables. Omitting `web.css` avoids it. If it were kept, every `--ui-*` value would need overriding.
- **Motion sweep.** The documented popup example uses `transition-[opacity,scale] duration-150` and `motion-reduce:transition-none`. `docs/ux-criteria.md` §5 requires `motion-safe:` on transitions of `scale-` and `transform`; a copy of the example would fail FreshGuard's source sweep. FreshGuard's `motion-safe:` rule must be applied to any ui-sdk class string it writes.
- **Runtime CSS.** ui-sdk "adds the rest of its CSS once a component mounts". Its CSP guidance covers a nonce meta tag, and without a nonce it uses constructed style sheets ([Content Security Policy](https://ui-sdk.dev/docs/vue/styling-and-animation#content-security-policy)). FreshGuard has no CSP in `internal/httpapi` today (`rg 'Content-Security-Policy' internal` found nothing), so this is a future constraint, not a present failure.
- Right-to-left works with `dir="rtl"` without a provider, and `presentation`/`side` accept logical values in beta.24 (changelog).

### 5. Components FreshGuard needs

| FreshGuard need | ui-sdk component | Assessment |
| --- | --- | --- |
| Confirm dialog, barcode dialog | `Dialog`, `AlertDialog` | Covered; costs 55.6 KB gzip for `Dialog` alone. Native `<dialog>` already works (#606 §7). Keep native. |
| Column chooser, account panel | `Popover` | Covered; the content is a dialog with a title, not a menu. |
| Action menu | `Menu` | Covered with arrows, typeahead and submenus; `presentation="auto"` is opt-in. |
| Batch Location select | `Select` (custom listbox, not native) | Covered, but it replaces a native control that already works. Keep native. |
| Tags input with suggestions | `Combobox multiple` + `ComboboxChips` + `ComboboxCreate` | Partly covered. Backspace removes the last chip; Create offers the query at `min-length`; comma-to-add, trim and case-insensitive de-duplication are wrapper work. No tags-input component. `TokenInput` is a prompt editor, not this. |
| Locations tree | `Tree` (with `TreeItemCheckbox`, `TreeGroup`, lazy children) | Strong fit; one tab stop, Left/Right/Home/End/`*` documented. |
| Tabs (if the redesign adds them) | `Tabs` | Covered, APG tabs pattern. |
| Toast host | `Toast` | Covered by the docs; its `aria-live` politeness was not checked in this research. |

### 6. Vue 3.5 compatibility and framework fit

- Peer `vue >=3.5`, so it fits FreshGuard's `^3.5.46`. Vapor mode needs Vue 3.6 and `vaporInteropPlugin` ([Installation](https://ui-sdk.dev/docs/vue/installation#use-with-vapor-mode)); FreshGuard does not use Vapor.
- The Vue package is a lockstep pair with `@ui-sdk/core`: every Vue release names one core version, and core's peer range is `^0.1.0-beta.24`. An upgrade moves both.
- Popups use the Popover API (`showPopover`) and CSS anchor positioning when `CSS.supports` reports it, with a JavaScript fallback in `foundation/platform/anchoring.js`. Android's WebView (minSdk 26, updatable) and iOS Safari are the browsers that would decide this in practice. Both would need the manual device pass from `ux-criteria.md` §11.

### 7. Testing kit

`@ui-sdk/core/testing` exports `checkPattern`, `checkDirection`, `checkServer`, `mount`, `settle` and a `partAttrs`/`partState` pair. The core testing page shows `checkPattern` after `settle` on any rendered element, and says jsdom needs stubs for `showPopover`, `hidePopover` and `getAnimations` (core docs, "Testing in a Framework"). That is a workable Vitest path for FreshGuard, and it would mean a second kind of test beside `data-test` assertions. Browser checks still need a real browser.

### 8. Licence

Apache-2.0 for `@ui-sdk/vue`, `@ui-sdk/core` and the repository (`LICENSE`, package manifests). The README's "Beta terms" section points to Vercel's public beta agreement. Compatible with FreshGuard's use; the beta terms are the commercial caveat.

### 9. Maintainers, cadence and breaking-change risk

- Repository `vercel-labs/ui`: created 2026-10-26, 8,537 stars, 243 open issues, last pushed 2026-12-04 (GitHub API, 2026-12-04).
- Commits (GitHub API, 1,111 total): `shadcn` 979, `benjamincanac` 67, `shuding` 40, bots 24. One account authored 88 % of commits, including the Vue fixes.
- Daily activity from 2026-11-22 to 2026-12-03 ran from 9 to 87 commits a day.
- Releases: 20 betas on npm. Four landed in the final five days: `beta.19` (2026-11-27), `beta.20` (2026-11-29), `beta.23` (2026-11-30), `beta.24` (2026-12-03). The changelog has a `beta.22` entry that only bumps core, but `beta.22` is not on npm.
- Breaking-change record. Before `beta.1` there were explicit renames (`feat(web)!: rename the trigger menu's select event to itemselect`, `refactor(core): rename createHistory to createUndoStack`, `feat(web): rename defineParts to createParts`). After `beta.1` the changelog and commits record many behaviour changes as patch items, for example `@ui-sdk/vue` beta.24 "A Button with its own `@click` in a part's `#render` slot runs both its click and the part's, its own first, instead of neither" and core "Refuse an agent's `setValue` that releases a disabled toggle..." (core `CHANGELOG.md`, `0e2ca5b`). No migration guide is linked from the release notes.
- Reka, for comparison: five stable releases between 2026-08-10 and 2026-11-27 (`2.10.2`, `2.10.4`, `2.10.5`, `2.11.0`, `2.12.0`), and a published `3.0.0-alpha.0` for the next major (2026-11-05).

### 10. Agent bridge (delivery-level only)

`createAgent` (re-exported from `@ui-sdk/vue/agent` from core) snapshots components, their state and their actions for an agent, and can register WebMCP tools with a supporting browser (`docs/agents.md`, core). Upstream has `agent.security.spec.ts` and `agent.rules.spec.ts`. The surface is a page-level control channel for an AI agent. It is not a component requirement. FreshGuard should not ship it in the SPA or the Android-served page. If the team wants agent-operable development tooling, it belongs in dev-only code, behind its own decision.

---

## Part II — Measurements

### Method

Same as #606 (Vite 8.4.0 library mode, `vue` externalised, minified ES output, `codeSplitting: false`, `gzip -9`, CSS excluded). The entry file exports the named parts that each component's documented composition uses. `@ui-sdk/core` is bundled, because it is a required peer and its code runs in every page.

Harness check: I re-measured #606's recommended Reka set with the same config and got **222,095 bytes minified, 54,888 gzip**, against #606's 222,092 and 54,884. The difference of 4 bytes is the export list, so the two rows are comparable.

Scratch directory: `/tmp/uisdk-617-bench` (outside the repository). Versions: `vue@3.5.46`, `vite@8.4.0`, `@ui-sdk/vue@0.1.0-beta.24`, `@ui-sdk/core@0.1.0-beta.24`, `reka-ui@2.12.0`.

### Results

| Entry and exported parts | Minified bytes | Gzip bytes |
| --- | ---: | ---: |
| ui-sdk **recommended-equivalent**: Menu, Popover, Combobox with chips and create | 349,784 | **100,045** |
| ui-sdk **like #606 broad**: the above + Dialog + Select | 398,617 | **110,171** |
| ui-sdk **broad + Tabs + Tree** | 463,751 | 127,917–127,927 |
| ui-sdk TokenInput + TriggerMenu (prompt editor, for reference) | 230,825 | 69,432 |
| ui-sdk one Menu (Menu, Trigger, Content, Item) | 233,818 | 68,494 |
| ui-sdk one Select | 264,876 | 78,197 |
| ui-sdk one Dialog | 186,312 | **55,557** |
| ui-sdk one Tree | 111,353 | 33,132 |
| ui-sdk one Tabs | 85,537 | 25,890 |
| ui-sdk floor: one Button (pulls in core) | 44,426 | 14,275 |
| ui-sdk root barrel `@ui-sdk/vue` (everything) | 1,215,414 | 329,409 |
| **Reka recommended**, #606 method, re-measured here | 222,095 | **54,888** |
| **Reka broad**, from #606 (Dialog, DropdownMenu, Popover, Combobox, Select, TagsInput) | 272,548 | 65,235 |
| `@ui-sdk/core/web.css` (optional stylesheet, not JS) | 87,266 raw | 12,663 |

Ratios: ui-sdk recommended-equivalent ÷ Reka recommended = **1.82**. ui-sdk like-#606-broad ÷ Reka broad = **1.69**. The ui-sdk broad row adds Tabs and Tree, which the Reka broad set does not, so it is not like-for-like.

### Direct dependencies

- ui-sdk: **0** runtime dependencies in both packages. Peers: `vue`, `@ui-sdk/core` (required); `nuxt`, `@nuxt/kit`, `@nuxt/schema` (optional). A Vite app needs `@ui-sdk/core` installed beside `@ui-sdk/vue`, and nothing else.
- Reka: **9** direct runtime dependencies, which bring `@floating-ui/*`, `@tanstack/virtual-core`, `@vueuse/*`, `@internationalized/*` and others into the installed tree (`pnpm ls --prod` in the scratch install).

The bundle gap is therefore not a dependency-count gap. ui-sdk ships more code per interaction, and the cost sits in its own core: `Button` alone costs 14,275 bytes gzip.

---

## Part III — Decision

1. **Keep #606's plan.** Reka behind local wrappers for menus, popovers, the tags-with-suggestions composition and any comboboxes. Native `<dialog>` and native `<select>` stay.
2. **Do not adopt ui-sdk as the component layer.** The bundle and beta-churn risks outweigh the coverage gain, and the tags-input gap remains a FreshGuard wrapper either way.
3. **Borrow the ideas, not the package.** The Tree and Combobox-chips patterns in ui-sdk's docs are a useful reference when writing FreshGuard's Reka wrappers. Use the docs, not a second library.
4. **Revisit** when ui-sdk leaves beta with a published breaking-change policy, when `@ui-sdk/vue` names an accessibility bar it tests against (WCAG 2.2 AA, target size, WebKit and Chromium), and when a Reka gap appears that a wrapper cannot close.

If the team wants ui-sdk anyway, the minimum conditions are: pin the exact beta pair; omit `web.css` and write FreshGuard's own tokens; add `motion-safe:` to every transition; run the `ux-criteria` axe tags against each part; and run the upstream `vue` project's specs and the device pass on Android WebView and iOS Safari before adoption.

---

## Sources

Primary, as read on 2026-12-04.

- ui-sdk docs (llms.txt, generated per release): [Vue](https://ui-sdk.dev/docs/vue/llms.txt), [Core](https://ui-sdk.dev/docs/core/llms.txt), [Agents](https://ui-sdk.dev/docs/agents/llms.txt).
- ui-sdk component pages (shipped in `@ui-sdk/vue@0.1.0-beta.24/docs/components/`): [Dialog](https://ui-sdk.dev/docs/vue/components/dialog), [Combobox](https://ui-sdk.dev/docs/vue/components/combobox), [Select](https://ui-sdk.dev/docs/vue/components/select), [Menu](https://ui-sdk.dev/docs/vue/components/menu), [Popover](https://ui-sdk.dev/docs/vue/components/popover), [Tabs](https://ui-sdk.dev/docs/vue/components/tabs), [Tree](https://ui-sdk.dev/docs/vue/components/tree), [TokenInput](https://ui-sdk.dev/docs/vue/components/token-input). Shipped docs: `docs/llms.txt`, `docs/popups.md`, `docs/styling-and-animation.md`, `docs/installation.md`.
- Core docs: [Testing in a Framework](https://ui-sdk.dev/docs/core/testing) (`@ui-sdk/core/docs/core.md`, "Testing in a Framework"); [Agents](https://ui-sdk.dev/docs/agents) (`@ui-sdk/core/docs/agents.md`).
- npm registry: [`@ui-sdk/vue`](https://registry.npmjs.org/@ui-sdk/vue), [`@ui-sdk/core`](https://registry.npmjs.org/@ui-sdk/core), [`reka-ui`](https://registry.npmjs.org/reka-ui), [`@headlessui/vue`](https://registry.npmjs.org/@headlessui/vue) (context only). Tarballs: `npm pack @ui-sdk/vue@0.1.0-beta.24`, `npm pack @ui-sdk/core@0.1.0-beta.24`.
- Repository `vercel-labs/ui` (GitHub API and shallow clone on 2026-12-04): [repository](https://github.com/vercel-labs/ui), [`ACCESSIBILITY.md`](https://github.com/vercel-labs/ui/blob/main/ACCESSIBILITY.md), [`packages/vue/CHANGELOG.md`](https://github.com/vercel-labs/ui/blob/main/packages/vue/CHANGELOG.md), [`packages/core/CHANGELOG.md`](https://github.com/vercel-labs/ui/blob/main/packages/core/CHANGELOG.md), [`README.md` "Beta terms"](https://github.com/vercel-labs/ui#beta-terms), [`tests/playwright.config.ts`](https://github.com/vercel-labs/ui/blob/main/tests/playwright.config.ts), [`tests/specs/dialog.a11y.spec.ts`](https://github.com/vercel-labs/ui/blob/main/tests/specs/dialog.a11y.spec.ts), [`size-budget.json`](https://github.com/vercel-labs/ui/blob/main/size-budget.json), [releases](https://github.com/vercel-labs/ui/releases).
- Reka UI: [registry manifest 2.12.0](https://registry.npmjs.org/reka-ui/2.12.0), [v2.12.0 release](https://github.com/unovue/reka-ui/releases/tag/v2.12.0), and the Reka claims in #606 (`docs/research/vue-primitives-and-icons.md`).
- W3C APG: [Dialog (Modal)](https://www.w3.org/WAI/ARIA/apg/patterns/dialog-modal/), [Combobox with list autocomplete](https://www.w3.org/WAI/ARIA/apg/patterns/combobox/examples/combobox-autocomplete-list/), [Tabs](https://www.w3.org/WAI/ARIA/apg/patterns/tabs/).
- FreshGuard: [`docs/ux-criteria.md`](../ux-criteria.md), [`docs/REWRITE.md`](../REWRITE.md) (D13, D31), [`docs/android.md`](../android.md), [`AGENTS.md`](../../AGENTS.md).
- Measurement scripts and the entries file list are in `/tmp/uisdk-617-bench` (scratch, not committed). The config is #606's (`vite.bench.config.mjs`).
