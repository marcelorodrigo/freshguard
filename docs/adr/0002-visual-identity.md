# ADR 0002 — A warm, measured visual identity

- **Status:** accepted; the token rewrite it specifies lands with the first redesigned screen, and this document is that pull request's reference.
- **Date:** 2026-12-04
- **Baseline:** three complete directions prototyped for [#608](https://github.com/marcelorodrigo/freshguard/issues/608) and measured against the bar in [`docs/ux-criteria.md`](../ux-criteria.md). The prototypes are throwaway; this document is the durable record, so it carries the token values themselves.

## Context

The SPA paints through 40 semantic tokens in `web/src/style.css`, but every one of them resolves into Tailwind's own palette — `--surface: var(--color-white)`, `--accent: var(--color-emerald-700)` — so the product's identity is the default palette plus a green. A source gate (`style.test.ts`) keeps screens from naming a raw colour; a parity harness (`tokenParity.ts`) resolves the chain. Neither asks whether the palette is *good*, or whether it is readable for everyone who will use a kitchen tablet.

[The redesign map](https://github.com/marcelorodrigo/freshguard/issues/604) asks for a fresh, warm, calm, confident identity and a new colour system, with the emerald/slate palette explicitly not a constraint. [#607](https://github.com/marcelorodrigo/freshguard/issues/607) had already turned "good" into something measurable: a **declared** list of token pairs, 4.5:1 for text and 3:1 for non-text, checked in both schemes, with colour never the sole carrier of a state.

#608 built three directions on one markup tree — Harvest (cream paper, basil brand, soft geometry), Cold Room (cool glass, teal brand, tight geometry) and Stone & Ink (near-neutral page, plum accent, editorial rhythm) — and measured all three against the same pair list. The comparison is what this decision rests on, and it produced two findings that outlived the prototypes.

**A brand colour cannot double as the "fresh" state mark.** With a green brand there is no triple of hues that stays 3:1-distinguishable against the page under protanopia and deuteranopia: basil and brick collapse onto one hue, and only lightness separates them. The green direction had *no* solution at all; the teal and plum directions had solutions only by spreading the marks across a lightness ladder. A state legend therefore cannot be "brand for fine, amber for soon, red for expired" — that is one colour too many.

**A hairline is not a boundary.** WCAG 1.4.11 asks 3:1 where the border is the only thing identifying a control. That is the input border and the focus ring; a separator between two rows identifies nothing, and declaring it would paint a table like a grid.

## Decision

1. **The identity is the warm variant of the tight direction — "Grass on Chalk".** The geometry and density of the second direction (8/12/18 px radii, 56 px rows, spaced uppercase labels, 24 px section rhythm, a 15 px body at 1.58), on a canvas that no longer reads clinical: neutrals at hue 70 (light) and 62 (dark) with chroma ≤ 0.014, and a **grass** brand at OKLCH 146 — the warmest green that still reads as a different family from the mustard that means "expires today" (70° of separation).

2. **Colour is authored, not inherited.** Every token in `style.css` becomes an OKLCH literal. No token references Tailwind's `--color-*` palette: a Tailwind palette refresh must not repaint the product, and a colour decision must be readable in one file.

3. **The token architecture keeps its names and gains three.** `surface*`, `ink*`, `line*`, `accent*`, `warn*`, `danger*` stay as they are, so no screen has to be rewritten to be repainted. `info*` is retired: it painted two surfaces, and it is the region between the brand and the danger hue that the palette does not have room for. **`--mark-fresh`, `--mark-today`, `--mark-expired` are new** and are the only tokens allowed to carry a state on their own. "Expires soon" is not a fourth colour: it is today's mark drawn as a 1.5 px ring, so the legend stays three colours wide and the step is carried by shape.

4. **The declared pair list is the contract.** 26 pairs, both schemes, 19 at 4.5:1 and 7 at 3:1, with the ratios below. The list lives in a unit test carrying `web/src/contrast.ts` — OKLCH → sRGB, the WCAG formula, Machado's dichromacy matrices, OKLab distance — and a new colour relationship enters the palette by adding a pair, not by looking right.

5. **Hue marks an exception; lightness carries meaning.** A state mark must stay ≥ 0.08 OKLab from the other two under protanopia, deuteranopia and tritanopia *and* differ by ≥ 0.08 WCAG luminance in greyscale. That is why `--mark-fresh` is neutral: "nothing to do" is the absence of colour. Exceptions are what the page draws attention to, and the legend becomes skimmable for the ~8 % of men who cannot separate the green from the red.

6. **One typeface: Figtree.** A variable OFL face, self-hosted as one 20 KB woff2 (latin, which covers `en` and `pt-BR`), `font-display: swap`, with a metric-matched system fallback. Display 680 weight at −0.024em, body 15 px at 1.6, tabular numerals everywhere a quantity or a date appears, and no second family. Sora was rejected as too technical for a household, Instrument Sans as too editorial at 30 KB; both were prototyped on this palette.

7. **The frame is fixed, so screens inherit it instead of inventing it.** A 4 px spacing base with one rhythm token; exactly three radii; line-first elevation with at most two shadow levels; three durations (100/160/220 ms) and two easings, with every transform, scale or rotate behind `motion-safe:` and opacity/colour transitions exempt; 44 px primary controls, 36 px dense secondary controls on desktop, 56 px rows.

8. **The freeze list is untouched.** System/Light/Dark only, no accent picker, no per-origin palette, no high-contrast variant. Two branches are the whole surface, which is what makes the pair list finite.

## The palette

Values are the authored literals. `oklch(L% C H)`; L is perceptual lightness, so a token's position in its ramp is legible without a converter.

| Token | Light | Dark |
| --- | --- | --- |
| `--surface` | `oklch(98.6% 0.006 70)` | `oklch(22% 0.012 62)` |
| `--surface-raised` | `oklch(99.8% 0.003 70)` | `oklch(26% 0.014 62)` |
| `--surface-sunken` | `oklch(96.6% 0.008 70)` | `oklch(18.5% 0.011 62)` |
| `--surface-muted` | `oklch(93.8% 0.011 68)` | `oklch(30% 0.014 62)` |
| `--surface-inverse` | `oklch(23% 0.014 60)` | `oklch(94% 0.008 70)` |
| `--surface-inverse-hover` | `oklch(29% 0.016 60)` | `oklch(88% 0.01 70)` |
| `--ink` | `oklch(21% 0.012 60)` | `oklch(96% 0.008 70)` |
| `--ink-strong` | `oklch(31% 0.011 62)` | `oklch(89% 0.009 70)` |
| `--ink-muted` | `oklch(42% 0.01 65)` | `oklch(81% 0.01 70)` |
| `--ink-subtle` | `oklch(48% 0.009 68)` | `oklch(72% 0.011 70)` |
| `--ink-faint` | `oklch(58% 0.009 70)` | `oklch(62% 0.012 70)` |
| `--line` | `oklch(89.5% 0.009 70)` | `oklch(32% 0.013 62)` |
| `--line-strong` | `oklch(65% 0.013 70)` | `oklch(56% 0.016 62)` |
| `--line-muted` | `oklch(93.5% 0.008 70)` | `oklch(28% 0.011 62)` |
| `--accent` | `oklch(46% 0.13 146)` | `oklch(76% 0.12 146)` |
| `--accent-strong` | `oklch(38% 0.11 146)` | `oklch(84% 0.12 146)` |
| `--accent-ink` | `oklch(38% 0.11 146)` | `oklch(85% 0.1 146)` |
| `--on-accent` | `oklch(99% 0.004 120)` | `oklch(20% 0.03 146)` |
| `--accent-line` | `oklch(79% 0.06 146)` | `oklch(46% 0.08 146)` |
| `--accent-focus` | `oklch(57% 0.145 146)` | `oklch(82% 0.125 146)` |
| `--accent-surface` | `oklch(96% 0.032 146)` | `oklch(28% 0.045 146)` |
| `--accent-surface-strong` | `oklch(92% 0.055 146)` | `oklch(34% 0.06 146)` |
| `--accent-muted` | `oklch(51% 0.11 146)` | `oklch(74% 0.11 146)` |
| `--accent-line-soft` | `oklch(88% 0.05 146)` | `oklch(39% 0.06 146)` |
| `--accent-ink-strong` | `oklch(29% 0.1 146)` | `oklch(93% 0.075 146)` |
| `--accent-highlight` | `oklch(74% 0.15 146)` | `oklch(87% 0.12 146)` |
| `--danger` | `oklch(50% 0.18 26)` | `oklch(66% 0.17 26)` |
| `--danger-strong` | `oklch(43% 0.17 26)` | `oklch(74% 0.16 26)` |
| `--on-danger` | `oklch(99% 0.004 26)` | `oklch(18% 0.03 26)` |
| `--danger-ink` | `oklch(45% 0.17 26)` | `oklch(80% 0.13 27)` |
| `--danger-line` | `oklch(84% 0.055 26)` | `oklch(41% 0.09 26)` |
| `--danger-surface` | `oklch(95% 0.028 26)` | `oklch(29% 0.055 27)` |
| `--danger-surface-strong` | `oklch(90.5% 0.05 26)` | `oklch(35% 0.075 26)` |
| `--danger-ink-strong` | `oklch(37% 0.16 26)` | `oklch(90% 0.08 26)` |
| `--danger-line-strong` | `oklch(77% 0.09 26)` | `oklch(49% 0.11 26)` |
| `--warn` | `oklch(72% 0.14 76)` | `oklch(80% 0.13 78)` |
| `--warn-surface` | `oklch(95.5% 0.055 80)` | `oklch(29.5% 0.05 78)` |
| `--warn-ink` | `oklch(40% 0.09 74)` | `oklch(88% 0.1 82)` |
| `--warn-ink-strong` | `oklch(33% 0.08 74)` | `oklch(94% 0.09 82)` |
| `--warn-muted` | `oklch(46% 0.1 74)` | `oklch(80% 0.12 78)` |
| `--warn-line` | `oklch(84% 0.095 80)` | `oklch(43% 0.08 78)` |
| `--warn-ink-soft` | `oklch(61% 0.12 76)` | `oklch(71% 0.13 78)` |
| `--mark-fresh` | `oklch(62% 0.01 70)` | `oklch(60% 0.012 70)` |
| `--mark-today` | `oklch(54% 0.115 76)` | `oklch(84% 0.13 78)` |
| `--mark-expired` | `oklch(42% 0.16 26)` | `oklch(76% 0.165 26)` |
| `--overlay` | `oklch(19% 0.012 60 / 0.42)` | `oklch(11% 0.012 62 / 0.62)` |

## The declared pairs

| Pair | Where | Min | Light | Dark |
| --- | --- | --- | --- | --- |
| `--ink` on `--surface` | body copy | 4.5 | 17.04 | 15.42 |
| `--ink-strong` on `--surface` | secondary paragraphs | 4.5 | 12.66 | 12.46 |
| `--ink-muted` on `--surface` | labels and meta | 4.5 | 8.14 | 9.59 |
| `--ink-subtle` on `--surface` | quiet meta, placeholders | 4.5 | 6.29 | 6.98 |
| `--ink` on `--surface-raised` | card and list text | 4.5 | 17.62 | 13.85 |
| `--ink-muted` on `--surface-muted` | text on a tinted row | 4.5 | 7.06 | 7.56 |
| `--ink-strong` on `--surface-sunken` | text in a sunken well | 4.5 | 11.94 | 13.40 |
| `--ink-faint` on `--surface` | decorative glyph, disabled edge | 3 | 4.12 | 4.75 |
| `--on-accent` on `--accent` | primary button label | 4.5 | 6.55 | 8.76 |
| `--accent-ink` on `--accent-surface` | brand text on its tint | 4.5 | 8.60 | 9.41 |
| `--accent-ink-strong` on `--accent-surface-strong` | strong brand card | 4.5 | 10.88 | 9.57 |
| `--accent` on `--surface` | link, brand text | 4.5 | 6.46 | 8.45 |
| `--on-danger` on `--danger` | destructive button label | 4.5 | 6.39 | 5.62 |
| `--danger-ink` on `--danger-surface` | expired badge text | 4.5 | 6.93 | 7.13 |
| `--danger-ink-strong` on `--danger-surface-strong` | strong danger card | 4.5 | 8.11 | 8.08 |
| `--danger` on `--surface` | danger text on the page | 4.5 | 6.33 | 5.16 |
| `--warn-ink` on `--warn-surface` | expiry badge text | 4.5 | 8.10 | 9.67 |
| `--warn-ink-strong` on `--warn-surface` | expiring-today badge text | 4.5 | 10.70 | 11.38 |
| `--warn-muted` on `--surface` | expiry date text on the page | 4.5 | 6.97 | 9.17 |
| `--line-strong` on `--surface-raised` | control border on a card | 3 | 3.22 | 3.33 |
| `--line-strong` on `--surface` | input border on the page | 3 | 3.11 | 3.71 |
| `--accent-focus` on `--surface` | focus ring on the page | 3 | 4.03 | 10.38 |
| `--accent-focus` on `--surface-raised` | focus ring on a card | 3 | 4.17 | 9.32 |
| `--mark-fresh` on `--surface` | state dot: nothing to do | 3 | 3.50 | 4.39 |
| `--mark-today` on `--surface` | state dot: expires today | 3 | 4.95 | 10.48 |
| `--mark-expired` on `--surface` | state dot: expired | 3 | 8.82 | 7.21 |


## The state marks

Separation is measured after simulating each dichromacy and after removing hue entirely; the bar is 0.08 (four just-noticeable steps).

| Scheme | Pair | Protanopia | Deuteranopia | Tritanopia | Greyscale |
| --- | --- | --- | --- | --- | --- |
| light | `--mark-fresh` vs `--mark-today` | 0.145 | 0.125 | 0.118 | 0.084 |
| light | `--mark-fresh` vs `--mark-expired` | 0.287 | 0.201 | 0.245 | 0.174 |
| light | `--mark-today` vs `--mark-expired` | 0.185 | 0.119 | 0.128 | 0.089 |
| dark | `--mark-fresh` vs `--mark-today` | 0.241 | 0.276 | 0.244 | 0.369 |
| dark | `--mark-fresh` vs `--mark-expired` | 0.086 | 0.171 | 0.203 | 0.171 |
| dark | `--mark-today` vs `--mark-expired` | 0.155 | 0.105 | 0.138 | 0.198 |

## Rejected

| Option | Why not |
| --- | --- |
| Harvest — cream paper, basil brand (OKLCH 124), soft radii | The warmest of the three and the most tactile, but a basil brand is 44° from the expiry mustard and 96° from danger: the two colours a household has to read at a glance sit closest to the brand, and the state legend has no three-hue solution at 3:1. |
| Stone & Ink — near-neutral page, plum accent (OKLCH 315) | The best hierarchy of the three: with almost no chroma on the page, plum appears only where the household acts. It is also the coldest, and it makes the identity rest entirely on type and space — the hardest thing to keep warm at 360 px. |
| Keeping emerald/slate | The replaced panel's palette. `emerald-600` sits at OKLCH hue 163, 87° from the expiry mustard and in the same family as the "fresh" reading — which is exactly the slot the state marks cannot afford to give the brand. It also references Tailwind's palette, so a dependency bump repaints the product. |
| Teal brand (OKLCH 200) | The first pass of the direction: crisp and functional, but on a kitchen tablet it read as clinical. Rejected on the owner's review, not on measurement. |
| A green, teal or plum brand-coloured state dot | Measurement: no lightness ladder left once the mark must also clear 3:1 against the page, and under dichromacy the hues collapse. |
| Two typefaces (one display, one text) | +15 KB on the wire for a contrast the weight axis already provides, and two metric-matched fallbacks to maintain. |

## Consequences

- Every screen repaints through tokens; no screen is edited for colour, and none may paint a raw colour (`style.test.ts` already enforces the second half).
- A palette change is now a measurement job: the pair test fails in both schemes, or the change is not done.
- State dots must use `--mark-*`. Painting a state with `--danger` or `--warn-ink` is the regression this ADR exists to prevent, and the pair list does not cover it — the state-mark test is what does.
- The Android shell is unaffected: no colour crosses the bridge, and the WebView inherits both branches as it does today.
- `docs/REWRITE.md` gains D33; `docs/ux-criteria.md` §2 gains a pointer to this list, because a declared pair list with no home in code cannot be checked.
- Wire cost: 20 KB of font against the 30 MB binary budget, and the emerald ramps leave the CSS bundle.

## What the implementation inherits

The token names and values above, the pair list, the state-mark rule, the type/space/shape/motion scales, and the structure of the specimen page the prototypes shared. The first implementation ticket declares these tokens in `web/src/style.css`, adds `web/src/contrast.ts` with the pair test, and repaints from there; no ticket after it decides a colour.
