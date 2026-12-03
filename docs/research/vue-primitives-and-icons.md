# Vue primitives and icons for the redesign

- **Issue:** [#606](https://github.com/marcelorodrigo/freshguard/issues/606), part of [Wayfinder #604](https://github.com/marcelorodrigo/freshguard/issues/604)
- **Research date:** 2026-12-03 (UTC); package versions below are a dated snapshot, not a request to install them.
- **Status:** resolved; research only. No production dependency or source file was changed.

## Recommendation in brief

**Adopt Reka UI selectively, keep suitable native HTML controls, and adopt Lucide's current scoped Vue package.** Use local, strictly typed SFC wrappers around Reka for action menus, popovers, comboboxes, and the tags-with-suggestions composition. Keep the existing native `<dialog>` and small native `<select>` controls rather than rewriting working browser behaviour. Use named imports from `@lucide/vue`, never the deprecated `lucide-vue-next` name and never a runtime icon API by default.

This is not a recommendation to install a shadcn-vue application or to copy a second visual system. FreshGuard should continue to own its markup, semantic Tailwind tokens, English/pt-BR copy, validation, and domain rules. Reka owns only non-native interaction machinery; Lucide owns SVG paths and icon components.

The decisive tradeoff is coverage and currency versus dependency cost. Reka's stable release covers all of the likely custom primitives and was current at research time, while Headless UI's Vue release was more than two years old and has no tags-input component. Ark UI is a credible, current fallback, but its substantially larger direct dependency surface and measured bundle did not offer FreshGuard a compensating advantage. A fully hand-written expansion would avoid that cost but would leave FreshGuard responsible for precisely the menu/combobox focus and keyboard behaviour that D13 intended to outsource. The evidence and versioned sources follow.

---

## Part I — Sourced findings

### 1. FreshGuard's actual requirements

1. The SPA has Vue `^3.5.46`, Vite `^8.4.0`, strict TypeScript tooling, Tailwind 4, Vitest/jsdom, and no primitive or icon package in its runtime dependencies. D13 nevertheless prescribes shadcn-vue-style local components on Reka UI. Sources: [`web/package.json` at the research base](https://github.com/marcelorodrigo/freshguard/blob/7cacc1c/web/package.json), [`vite.config.ts`](https://github.com/marcelorodrigo/freshguard/blob/7cacc1c/web/vite.config.ts), and [D13 in `docs/REWRITE.md`](https://github.com/marcelorodrigo/freshguard/blob/7cacc1c/docs/REWRITE.md#decision-log).
2. `ModalDialog` already uses native `showModal()`/`close()` and mirrors a controlled `open` prop. `ConfirmDialog` builds on it; `BarcodeScanner` passes an `aria-labelledby` attribute through it. Sources: [`ModalDialog.vue`](https://github.com/marcelorodrigo/freshguard/blob/7cacc1c/web/src/components/ModalDialog.vue), [`ConfirmDialog.vue`](https://github.com/marcelorodrigo/freshguard/blob/7cacc1c/web/src/components/ConfirmDialog.vue), and [`BarcodeScanner.vue`](https://github.com/marcelorodrigo/freshguard/blob/7cacc1c/web/src/components/BarcodeScanner.vue).
3. `ConfirmDialog` renders an `<h2>` but does not give the dialog an accessible name through `aria-labelledby` or `aria-label`. The WAI-ARIA dialog pattern requires the dialog container to have a label, normally through `aria-labelledby` referring to its visible title. Sources: [`ConfirmDialog.vue`](https://github.com/marcelorodrigo/freshguard/blob/7cacc1c/web/src/components/ConfirmDialog.vue) and [W3C APG, Dialog (Modal) Pattern, “WAI-ARIA Roles, States, and Properties”](https://www.w3.org/WAI/ARIA/apg/patterns/dialog-modal/#roles_states_properties).
4. The application uses `<details>/<summary>` for the user menu and column choosers, and repeats inline SVG paths across components and views. Sources: [`AppShell.vue`](https://github.com/marcelorodrigo/freshguard/blob/7cacc1c/web/src/components/AppShell.vue), [`ItemsListView.vue`](https://github.com/marcelorodrigo/freshguard/blob/7cacc1c/web/src/views/ItemsListView.vue), and [`ItemFormView.vue`](https://github.com/marcelorodrigo/freshguard/blob/7cacc1c/web/src/views/ItemFormView.vue).
5. `TagInput` owns trimming, case-insensitive deduplication, an eight-item suggestion cap, chip deletion, and Enter/comma/Backspace behaviour. Its suggestions are buttons in a `<ul>`; its keyboard handler does not implement Arrow/Escape option navigation or `aria-activedescendant`. Source: [`TagInput.vue`](https://github.com/marcelorodrigo/freshguard/blob/7cacc1c/web/src/components/TagInput.vue) and its [current unit tests](https://github.com/marcelorodrigo/freshguard/blob/7cacc1c/web/src/components/TagInput.test.ts).
6. Batch Location is deliberately a native `<select>`, and Quick Consume currently presents tiered-search results as ordinary page content rather than pretending the input itself is a popup combobox. Sources: [D13's surrounding deviation rows](https://github.com/marcelorodrigo/freshguard/blob/7cacc1c/docs/REWRITE.md#deviations), [`ItemFormView.vue`'s Location control](https://github.com/marcelorodrigo/freshguard/blob/7cacc1c/web/src/views/ItemFormView.vue), and [`QuickConsumeView.vue`](https://github.com/marcelorodrigo/freshguard/blob/7cacc1c/web/src/views/QuickConsumeView.vue). A custom Select/Combobox should therefore be introduced only where the redesign actually needs different interaction, not by rote conversion.
7. Android loads this same SPA in a WebView and has no second frontend, so these are browser-runtime choices with no Kotlin UI counterpart. Sources: [D12](https://github.com/marcelorodrigo/freshguard/blob/7cacc1c/docs/REWRITE.md#decision-log) and [`docs/android.md`](https://github.com/marcelorodrigo/freshguard/blob/7cacc1c/docs/android.md).

### 2. The accessibility bar is behavioural, not merely ARIA markup

These are specification requirements, not claims that a package automatically makes a screen accessible:

- A modal dialog makes outside content inert, contains Tab/Shift+Tab, moves focus inside on open, closes on Escape, and normally returns focus to its invoker. Destructive confirmations should consider focusing the least destructive action. Source: [W3C APG Dialog Pattern, keyboard interaction and focus notes](https://www.w3.org/WAI/ARIA/apg/patterns/dialog-modal/#keyboardinteraction).
- An editable combobox supports text editing, popup dismissal with Escape, option acceptance with Enter, and Arrow navigation; the listbox form can keep DOM focus on the input while moving assistive-technology focus with `aria-activedescendant`. Source: [W3C APG Combobox Pattern](https://www.w3.org/WAI/ARIA/apg/patterns/combobox/).
- A menu button opens a menu of commands or links, exposes `aria-haspopup` and `aria-expanded`, and places focus into the menu. It is not a generic container for arbitrary form markup. Source: [W3C APG Menu Button Pattern](https://www.w3.org/WAI/ARIA/apg/patterns/menu-button/) and the [Headless UI Popover guidance distinguishing Popovers from Menus](https://headlessui.com/v1/vue/popover#when-to-use-which).
- The HTML standard gives `<dialog>` native top-layer/modal behaviour and focusing steps through `showModal()`. Source: [WHATWG HTML, `dialog` and `showModal()`](https://html.spec.whatwg.org/multipage/interactive-elements.html#the-dialog-element). Thus replacing FreshGuard's working native dialog is not a prerequisite for accessible dialogs.

### 3. Primitive candidates: package and maintenance facts

| Option | Dated package facts | Coverage and API facts | Maintenance/license facts |
| --- | --- | --- | --- |
| **Reka UI** | `reka-ui@2.12.0`; peer `vue >=3.5.22`; MIT; **9 direct runtime dependencies**. [Exact registry manifest](https://registry.npmjs.org/reka-ui/2.12.0). | Documented Dialog, DropdownMenu, Popover, Combobox, Select, and TagsInput primitives. Components are uncontrolled by default and support controlled state; parts accept classes and expose state through data attributes. [Introduction](https://reka-ui.com/docs/overview/introduction), [Dialog](https://reka-ui.com/docs/components/dialog), [Combobox](https://reka-ui.com/docs/components/combobox), [TagsInput](https://reka-ui.com/docs/components/tags-input), and [styling](https://reka-ui.com/docs/guides/styling). | Stable `v2.12.0` released 2026-11-27; `v3.0.0-alpha.0` also exists, so a future major should be isolated behind wrappers rather than adopted accidentally. [Stable release](https://github.com/unovue/reka-ui/releases/tag/v2.12.0), [alpha release](https://github.com/unovue/reka-ui/releases/tag/v3.0.0-alpha.0), and [MIT license](https://github.com/unovue/reka-ui/blob/v2.12.0/LICENSE). |
| **Headless UI for Vue** | `@headlessui/vue@1.7.23`; peer `vue ^3.2.0`; MIT; **1 direct runtime dependency**. [Exact registry manifest](https://registry.npmjs.org/@headlessui/vue/1.7.23). | Documented Dialog, Menu, Popover, Combobox, and Listbox. Dialog has a controlled `open`/`close` API; Combobox and Listbox values support `v-model` or uncontrolled `defaultValue`. Menu/Popover expose open slot state rather than Reka's uniform root `v-model:open` API. [v1.7 Dialog](https://headlessui.com/v1/vue/dialog), [Combobox](https://headlessui.com/v1/vue/combobox), [Listbox](https://headlessui.com/v1/vue/listbox), [Menu](https://headlessui.com/v1/vue/menu), and [Popover](https://headlessui.com/v1/vue/popover). Its documented component set has no TagsInput. | Vue `v1.7.23` released 2024-09-09. This is evidence about the Vue package, **not** a claim that the whole Tailwind Labs repository is abandoned. [Versioned release](https://github.com/tailwindlabs/headlessui/releases/tag/%40headlessui/vue%40v1.7.23) and [MIT license](https://github.com/tailwindlabs/headlessui/blob/%40headlessui/vue%40v1.7.23/LICENSE). |
| **Ark UI for Vue** | `@ark-ui/vue@5.40.1`; peer `vue >=3.5.0`; MIT; **69 direct runtime dependencies**, chiefly version-aligned Zag packages. [Exact registry manifest](https://registry.npmjs.org/@ark-ui/vue/5.40.1) and [first-party package manifest](https://github.com/chakra-ui/ark/blob/%40ark-ui/vue%405.40.1/packages/vue/package.json). | Documented Dialog, Menu, Popover, Combobox, Select, and TagsInput; controlled `open` and `defaultOpen`, initial/final focus hooks, and detailed Zag change events. The Vue source also emits `update:open`. [Dialog docs](https://ark-ui.com/docs/components/dialog), [Combobox docs](https://ark-ui.com/docs/components/combobox), and [Dialog root types](https://github.com/chakra-ui/ark/blob/%40ark-ui/vue%405.40.1/packages/vue/src/components/dialog/dialog.types.ts). | `@ark-ui/vue@5.40.1` released 2026-11-23. [Versioned release](https://github.com/chakra-ui/ark/releases/tag/%40ark-ui/vue%405.40.1) and [MIT license](https://github.com/chakra-ui/ark/blob/%40ark-ui/vue%405.40.1/LICENSE). |
| **Native + hand-written** | No additional package in the [current dependency manifest](https://github.com/marcelorodrigo/freshguard/blob/7cacc1c/web/package.json). | Native Dialog/Select already cover part of the need. The current custom menu and tags suggestion interactions remain application-owned. [Current components](https://github.com/marcelorodrigo/freshguard/tree/7cacc1c/web/src/components). | No upstream UI dependency; FreshGuard owns every present and future browser/assistive-technology behaviour. |

PrimeVue and Vuetify do not change the shortlist. PrimeVue's unstyled mode still concerns installation and pass-through styling of a complete component suite, while Vuetify presents a full Material Design component framework; neither is the small, markup-owning primitive layer D13 describes. Sources: [PrimeVue unstyled mode](https://primevue.org/theming/unstyled/), [Vuetify introduction](https://vuetifyjs.com/en/introduction/why-vuetify/), and [current D13](https://github.com/marcelorodrigo/freshguard/blob/7cacc1c/docs/REWRITE.md#decision-log). This is an architectural-fit rejection, not a claim that either project is unmaintained.

### 4. Behavioural comparison against FreshGuard's components

#### Reka UI

- Dialog supports `defaultOpen`, controlled `open`/`v-model:open`, modal inertness, and preventable open/close auto-focus, outside-interaction, and Escape events. Its keyboard table includes Tab containment and Escape returning focus to the trigger. [Dialog API and keyboard interactions](https://reka-ui.com/docs/components/dialog).
- DropdownMenu supports controlled/uncontrolled open state, typeahead, roving tabindex, and menu checkbox/radio items. Popover supports controlled/uncontrolled open state and separate modal/non-modal behaviour. [DropdownMenu API/accessibility](https://reka-ui.com/docs/components/dropdown-menu) and [Popover API](https://reka-ui.com/docs/components/popover). These map respectively to command/link menus and mixed-content column or account panels; FreshGuard must still choose the right semantic pattern.
- Combobox supports controlled values/open state/search text, multiple selection, custom filtering, disabled items, and labelled groups. It documents Enter selection, Arrow navigation, and Escape restoring the selected input value. [Combobox API, filtering, and keyboard interactions](https://reka-ui.com/docs/components/combobox).
- TagsInput supports controlled/default arrays, delimiters, duplicate policy, item deletion, and paste/blur/Tab options. [TagsInput API](https://reka-ui.com/docs/components/tags-input). Most importantly, Reka's own story composes multiple Combobox with TagsInput using `ComboboxInput as-child` and `TagsInputInput`, which is directly relevant to FreshGuard's chips plus suggestions. [First-party TagsInputCombobox story](https://github.com/unovue/reka-ui/blob/v2.12.0/packages/core/src/TagsInput/story/TagsInputCombobox.story.vue). That example is a composition mechanism, not an implementation of FreshGuard's case-insensitive deduplication or arbitrary-tag policy.
- Styling is class-based, with `data-state` attributes and arbitrary variants; teleported content needs attention when using scoped styles. This fits static Tailwind classes without importing a palette or CSS theme. [Reka styling guide](https://reka-ui.com/docs/guides/styling) and [Tailwind arbitrary variants](https://tailwindcss.com/docs/adding-custom-styles#using-arbitrary-variants).
- Reka explicitly says accessible labels remain the integrator's responsibility. [Reka accessibility guide](https://reka-ui.com/docs/overview/accessibility). A library adoption therefore does not remove the `ConfirmDialog` naming issue or FreshGuard's obligation to localize labels.

#### Headless UI

Headless UI is attractive on direct dependency count and measured size. Its Dialog documents focus trapping, inert outside content, initial-focus selection, Escape dismissal, and controlled closure; its Menu and Combobox document Arrow/Escape/Enter behaviour. Sources: [Dialog focus management](https://headlessui.com/v1/vue/dialog#managing-initial-focus), [Menu keyboard interaction](https://headlessui.com/v1/vue/menu#keyboard-interaction), and [Combobox keyboard interaction](https://headlessui.com/v1/vue/combobox#keyboard-interaction). However, its Vue package release is the 2024 release cited above, its documented set lacks TagsInput, and its examples leave visual positioning/styling to the integrating markup. Those are coverage/maintenance facts, not evidence of inaccessible output.

#### Ark UI

Ark is technically credible rather than a straw man: it covers the same required components, documents focus trapping/restoration and combobox keyboard support, supports controlled/default state, and exposes useful initial/final-focus hooks. Sources: [Ark Dialog](https://ark-ui.com/docs/components/dialog) and [Ark Combobox](https://ark-ui.com/docs/components/combobox). Its costs are the 69 direct dependencies in its published manifest and the larger measured bundle below. Its Zag `*ChangeDetails` event model is also a second interaction vocabulary for FreshGuard wrappers to absorb; Reka already supplies the needed controlled `v-model` shape with less surface.

### 5. Reproducible bundle/dependency measurement

These numbers are **research measurements, not vendor claims and not whole-application predictions**. I built each entry on 2026-12-03 with Vue `3.5.46` and Vite `8.4.0`, using the exact package versions linked above. Vite library mode bundled each candidate and its runtime dependencies, externalized only `vue`, minified ES output, and disabled code splitting so lazy modal implementations were included. Sizes below are raw minified bytes and `gzip -9` bytes; CSS and FreshGuard's existing application code are excluded. Vite's library mode is documented in the [official build guide](https://vite.dev/guide/build#library-mode).

| Entry and explicitly imported surface | Minified bytes | Gzip bytes | Interpretation |
| --- | ---: | ---: | --- |
| **Reka recommended set:** DropdownMenu + Popover + Combobox + TagsInput, including the component parts needed by their documented anatomies | 222,092 | 54,884 | Selective adoption while retaining native Dialog and small native Select. |
| **Reka broad set:** Dialog + DropdownMenu + Popover + Combobox + Select + TagsInput | 272,548 | 65,235 | The cost ceiling measured for replacing all six areas, not the recommendation. |
| **Headless broad set:** Dialog + Menu + Popover + Combobox + Listbox | 150,617 | 35,959 | Smaller, but **not feature-equivalent**: no TagsInput and the older Vue release discussed above. |
| **Ark broad set:** Dialog + Menu + Popover + Combobox + Select + TagsInput, using corresponding named parts | 329,726 | 74,315 | Current and complete, but the largest measured primitive bundle. |
| **26 Lucide named icon components** | 11,408 | 3,750 | Demonstrates named-import tree-shaking rather than shipping the whole set. |
| **26 comparable Heroicons outline components** | 15,911 | 2,479 | Also small after tree-shaking; compression differs because component representations differ. |

For exact reproduction, the Reka recommended entry exported Root/Trigger/Portal/Content/Item/Separator for DropdownMenu; Root/Trigger/Portal/Content/Close for Popover; Root/Anchor/Input/Trigger/Portal/Content/Viewport/Item/ItemIndicator/Empty for Combobox; and Root/Item/ItemText/ItemDelete/Input for TagsInput. The broad entry added Dialog Root/Trigger/Portal/Overlay/Content/Title/Description/Close and Select Root/Trigger/Value/Portal/Content/Viewport/Item/ItemText/ItemIndicator. The 26 Lucide exports were Plus, Minus, X, Menu, ChevronDown, ChevronRight, Search, Package, MapPin, CalendarDays, Bell, User, LogOut, Trash2, Pencil, Check, QrCode, Sun, Moon, Monitor, ArrowLeft, ArrowRight, TriangleAlert, Info, CircleCheck, and LoaderCircle; the Heroicons entry used their closest outline equivalents.

To reproduce, create a temporary directory outside FreshGuard, install the exact packages with pnpm, make each listed surface a library entry that exports the named components, and use this Vite 8 configuration before running `vite build` and `gzip -9 -c dist/bundle.js`:

```ts
import { defineConfig } from 'vite';

export default defineConfig({
  build: {
    lib: { entry: process.env.BENCH_ENTRY!, formats: ['es'], fileName: () => 'bundle.js' },
    minify: true,
    outDir: 'dist',
    rollupOptions: {
      external: ['vue'],
      output: { codeSplitting: false },
    },
  },
});
```

The entries deliberately retain all listed exports, approximating an application that uses every listed part. They are not additive: components share code, a real screen may use fewer parts, and adding an icon or primitive to the existing SPA should be measured again in the real Vite build. Package download/unpacked size was not used as a proxy for shipped JavaScript. Any eventual dependency change must also run FreshGuard's normal audit and embedded-binary/runtime budgets in [`docs/REWRITE.md`](https://github.com/marcelorodrigo/freshguard/blob/7cacc1c/docs/REWRITE.md#budgets).

### 6. Icon options

| Option | Sourced facts | Consequence for FreshGuard |
| --- | --- | --- |
| **Lucide** | Current Vue package is `@lucide/vue`; v1 moved from `lucide-vue-next`. Each icon is a standalone typed Vue component rendering inline SVG, named imports are tree-shaken, and colour defaults to `currentColor`. [Official migration](https://lucide.dev/guide/vue/migration), [Vue getting started](https://lucide.dev/guide/vue/getting-started), and [TypeScript guide](https://lucide.dev/guide/vue/advanced/typescript). `1.87.0` was released 2026-12-03. [Release](https://github.com/lucide-icons/lucide/releases/tag/1.87.0) and [exact registry manifest](https://registry.npmjs.org/@lucide/vue/1.87.0). | Broad, active, neutral outline set; semantic token text colours flow through `currentColor`. Use the scoped name, not the old package. |
| **Heroicons** | `@heroicons/vue@2.2.0` provides individually imported Vue components in 24px outline/solid, 20px solid, and 16px solid variants; package `sideEffects` is false and Vue `>=3` is the peer. [Official Vue README/package metadata](https://github.com/tailwindlabs/heroicons/blob/v2.2.0/vue/README.md) and [registry manifest](https://registry.npmjs.org/@heroicons/vue/2.2.0). Source SVGs carry `aria-hidden="true"` and `currentColor`. [Example source SVG](https://github.com/tailwindlabs/heroicons/blob/v2.2.0/optimized/24/outline/plus.svg). Latest tagged release was 2024-11-18, and the README says contributions are for fixes rather than new icons/frameworks. [Release](https://github.com/tailwindlabs/heroicons/releases/tag/v2.2.0) and [contribution note](https://github.com/tailwindlabs/heroicons/blob/v2.2.0/vue/README.md#contributing). | A sound, smaller-gzip alternative if its fixed set and visual style are preferred; its age is less concerning for stable SVG paths than for interaction primitives. It offers no decisive advantage over Lucide here. |
| **Iconify for Vue** | `@iconify/vue` can render many sets, but a string icon name is loaded on demand from the Iconify API after mounting unless icon data is supplied locally. The same official docs expose `addIcon`/`addCollection` and passing icon data. [Vue component documentation](https://iconify.design/docs/icon-components/vue/) and [package manifest](https://registry.npmjs.org/@iconify/vue/5.0.5). | Do not use runtime API loading by default in a self-hosted SPA: it adds an external availability/network path. Bundled icon data removes that path but leaves little advantage over directly importing Lucide components for one coherent set. Choose Iconify only if a later design genuinely needs multiple icon families. |
| **Hand-written inline SVG** | FreshGuard already duplicates paths and correctly hides many decorative SVGs with `aria-hidden="true"`. [AppShell](https://github.com/marcelorodrigo/freshguard/blob/7cacc1c/web/src/components/AppShell.vue) and [QuickConsumeView](https://github.com/marcelorodrigo/freshguard/blob/7cacc1c/web/src/views/QuickConsumeView.vue). | Zero dependency and appropriate for a genuinely bespoke logo or one-off illustration, but a poor default for routine interface icons once a redesign expands the set. |

Lucide's accessibility defaults and rules are unusually explicit: icons ship with `aria-hidden="true"`; essential standalone icons can receive an accessible name; and an icon button's name belongs on the **button**, not its decorative icon. [Lucide Vue accessibility](https://lucide.dev/guide/vue/advanced/accessibility) and [in-depth icon accessibility](https://lucide.dev/guide/advanced/accessibility). Lucide is ISC-licensed and some derived Feather icons retain the MIT notice. [Lucide license](https://lucide.dev/license).

---

## Part II — Decision and implementation guidance

### 7. Decision and decisive tradeoffs

1. **Adopt `reka-ui` for non-native composite primitives.** It is the best fit because it covers menus, popovers, editable/multiple comboboxes, and TagsInput in one current, Vue-native, strictly typed integration; offers controlled and uncontrolled APIs; and leaves classes and colour tokens to FreshGuard. The 54,884-byte gzip measurement for the recommended surface is a real cost, as are nine direct dependencies, so imports must stay selective and measured.
2. **Do not rewrite native controls just for uniformity.** Keep `ModalDialog` on native `<dialog>` and add the missing title association. Keep Location on native `<select>` while its options remain a small, straightforward choice. Introduce Reka Select for a select-only custom design only when native styling/interaction is demonstrably insufficient, and Combobox where typing/filtering is required. This avoids spending bundle and migration risk on behaviour the browser already owns.
3. **Keep Ark UI as the fallback, not the default.** It is current and behaviourally complete. Change course to Ark if a required Reka behaviour fails the browser/WebView proof or Reka's maintenance deteriorates; do not carry both libraries.
4. **Do not choose Headless UI for the new component baseline.** Its smaller bundle is valuable, but the September 2024 Vue release, missing TagsInput, and less uniform open-state API outweigh that saving for a redesign intended to establish a maintained baseline.
5. **Do not expand the hand-written composite layer.** Retain native/hand-written shells and simple disclosure/navigation where their semantics suffice, but do not build another ARIA menu or combobox from scratch. D13's original rationale was correct; its blanket “on reka-ui primitives” wording was too broad.
6. **Adopt `@lucide/vue` with static named imports.** Lucide's active maintenance, Vue components, token-friendly `currentColor`, explicit accessibility defaults, and 3,750-byte gzip measurement for 26 icons make it the best default. Heroicons is acceptable if the visual designer strongly prefers it; choose one general-purpose set, not both.

### 8. Exact replacement recommended for D13

Replace the current D13 row's decision/rationale with wording along these lines when the implementation decision is recorded:

> **D13 — Local typed SFCs use native HTML where its semantics fit (`button`, `dialog`, small `select`) and `reka-ui` behind local wrappers for non-native composites (action menus, popovers, comboboxes, tags input). `@lucide/vue` named imports supply routine interface icons. FreshGuard owns all Tailwind classes, semantic tokens, localized labels, validation, and domain rules; there is no shadcn-vue runtime or generated visual system.**
>
> **Why:** Native controls avoid unnecessary replacement cost, while Reka removes application-owned menu/combobox keyboard, ARIA, focus, dismissal, and positioning machinery. Local wrappers preserve the redesign's visual freedom, keep FreshGuard's tag rules testable, and isolate upstream major-version changes. Lucide gives consistent tree-shaken inline SVGs with explicit decorative-icon defaults.
>
> **Rejected:** Expanding hand-written ARIA composites; replacing every native control; Headless UI's older and narrower Vue baseline; Ark UI's larger cost without a FreshGuard-specific advantage; PrimeVue/Vuetify; runtime API-loaded icons.

Also update the `AGENTS.md` Vue conventions at implementation time so they no longer say there is no component-library dependency after Reka is installed. D31's System/Light/Dark decision remains unchanged. Change the deviations about labelled batch buttons or native Location only if the implemented redesign actually changes those behaviours; this research does not itself change them.

### 9. Wrapper and styling contract

- Put reusable wrappers in FreshGuard's component tree with narrow props/events. Do not expose Reka's entire prop surface to views, import `reka-ui/internal`, or scatter primitive composition across screens.
- Keep an **action menu** for commands/links and a **popover** for mixed content such as the existing account/locale panel or native-checkbox column chooser. Do not apply `role="menu"` to arbitrary forms merely because they float.
- Implement one `TagInput` composition using multiple Combobox + TagsInput. Preserve the existing tests for trimming, case-insensitive duplicate suppression, eight suggestions, chip deletion, comma/Enter creation, and Backspace semantics. The wrapper, not Reka, owns arbitrary new-tag creation and the exact Enter behaviour when a suggestion is highlighted versus when a form should submit.
- Use static classes and semantic tokens on each primitive part, plus `data-[state=…]`, `data-[highlighted]`, and `data-[disabled]` variants as needed. Never import a candidate's palette/theme. Respect reduced motion for enter/exit transitions; primitives can remain mounted/unmounted without animating.
- Label every control in English and pt-BR. In particular, connect `ConfirmDialog`'s title with `aria-labelledby`, preserve barcode dialog naming, label TagsInput item-delete buttons, and use Reka's label primitives where applicable.
- For mobile comboboxes, decide whether opening should focus the input and summon the on-screen keyboard. Reka provides `focusOnOpen="false"` specifically to leave focus undisturbed on open; test rather than assuming desktop focus behaviour is desirable on a phone. [Reka's focus-on-open guidance](https://reka-ui.com/docs/components/combobox#keep-focus-on-open).
- Use named icon imports (`import { Plus, Search, X } from '@lucide/vue'`) and `class="size-*"`/token text colours. Do not use `import * as Icons` with dynamic lookup. A local explicit icon map is acceptable only if a component API truly needs icon selection, understanding that every icon in that map is retained.
- Leave Lucide's decorative default in place beside visible text. For icon-only buttons, put a translated `aria-label` or visually hidden text on the button and leave the SVG hidden. Keep visible text for unfamiliar or destructive actions; a tooltip is supplementary, not the accessible-name strategy.

### 10. Test and verification implications

FreshGuard currently uses Vitest with jsdom, while Reka itself has both ordinary Vitest and browser-test scripts and a small jsdom setup shim. Sources: [FreshGuard Vite test config](https://github.com/marcelorodrigo/freshguard/blob/7cacc1c/web/vite.config.ts), [Reka package scripts](https://github.com/unovue/reka-ui/blob/v2.12.0/packages/core/package.json), and [Reka test setup](https://github.com/unovue/reka-ui/blob/v2.12.0/packages/core/vitest.setup.ts).

Recommended test split:

1. **Keep Vue Test Utils/jsdom tests for FreshGuard-owned contracts.** Assert controlled `v-model` events, domain filtering/deduplication, labels, disabled/saving behaviour, rendered text, and `data-test` hooks. Do not snapshot third-party DOM or re-test every upstream keyboard case.
2. **Handle portals deliberately.** Reka content can teleport to `body`; either create a target and interact with the teleported component as the official Vue Test Utils guide demonstrates, or stub Teleport only for tests whose scope excludes popup content. Clean up the document between tests. [Vue Test Utils Teleport guide](https://test-utils.vuejs.org/guide/advanced/teleport.html).
3. **Add a narrow real-browser interaction suite during implementation.** Cover menu Arrow/Enter/Escape/focus return, native dialog Tab containment/Escape/focus return, and combobox Arrow/Enter/Escape plus arbitrary-tag Enter. Vitest Browser Mode runs tests natively in a browser and supports a Playwright provider. [Vitest Browser Mode](https://vitest.dev/guide/browser/). This is a development-tool decision, not another runtime dependency.
4. **Verify the actual Android WebView and desktop browsers manually at least once per new primitive.** Check touch targets, the software keyboard, visual-viewport resizing, scrolling/position collisions, focus restoration, screen-reader names, both locales, both schemes, and reduced motion. WebView reuse means no native duplicate screen or bridge work is needed.
5. **Run the normal gates when dependencies are implemented:** `make check`, `make audit`, the real SPA bundle inspection, and the size/RSS/cold-start budgets required for an embedded-asset dependency change. The temporary measurements in this document are not substitutes for those gates.

## Bottom line

D13 should be **updated and made real, not deleted**. Adopt Reka as the non-native interaction layer behind FreshGuard-owned SFCs; retain native Dialog and small Select controls; adopt `@lucide/vue` for consistent tree-shaken icons. That combination addresses the observed menu/tag keyboard gaps without surrendering the open visual direction to a component framework or replacing browser behaviour that already works.
