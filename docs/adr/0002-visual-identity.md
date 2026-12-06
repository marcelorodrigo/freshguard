# ADR 0002 — A warm, measured visual identity

- **Status:** accepted. The token rewrite it specifies lands with the first redesigned screen; this document is that pull request's reference, and the instrument below ships with the decision so its numbers can be reproduced rather than trusted.
- **Date:** 2026-12-04
- **Baseline:** the three directions prototyped for [#608](https://github.com/marcelorodrigo/freshguard/issues/608) and measured against the bar in [`docs/ux-criteria.md`](../ux-criteria.md). The prototypes are disposable; this document carries the token values themselves, because it is what survives them.

## Context

The SPA paints through 45 semantic tokens in `web/src/style.css`, but every one of them resolves into Tailwind's own palette — `--surface: var(--color-white)`, `--accent: var(--color-emerald-700)` — so the product's identity is the default palette plus a green. A source gate (`style.test.ts`) keeps screens from naming a raw colour; a parity harness (`tokenParity.ts`) resolves the chain. Neither asks whether the palette is *good*, or whether it is readable for everyone who will use a kitchen tablet.

[The redesign map](https://github.com/marcelorodrigo/freshguard/issues/604) asks for a fresh, warm, calm, confident identity and a new colour system, with the emerald/slate palette explicitly not a constraint. [#607](https://github.com/marcelorodrigo/freshguard/issues/607) had already turned "good" into something measurable: a **declared** list of token pairs, 4.5:1 for text and 3:1 for non-text, checked in both schemes, with colour never the sole carrier of a state.

#608 built three directions on one markup tree — Harvest (cream paper, basil brand, soft geometry), Cold Room (cool glass, teal brand, tight geometry) and Stone & Ink (near-neutral page, plum accent, editorial rhythm) — and measured all three against the same pair list. That comparison is what this decision rests on, and it produced two findings that outlived the prototypes.

**A brand colour cannot double as the "fresh" state mark.** With a green brand there is no triple of hues that stays 3:1-distinguishable against the page under protanopia and deuteranopia: basil and brick collapse onto one hue, and only lightness separates them. The green direction had *no* solution at all; the teal and plum directions had solutions only by spreading the marks across a lightness ladder. A state legend therefore cannot be "brand for fine, amber for soon, red for expired" — that is one colour too many.

**A hairline is not a boundary.** WCAG 1.4.11 asks 3:1 where the border is the only thing identifying a control. That is the input border and the focus ring; a separator between two rows identifies nothing, and declaring it would paint a table like a grid. The same reading is why the outline of a badge is not declared: the badge is identified by its text and its fill.

## Decision

1. **The identity is the warm variant of the tight direction — "Grass on Chalk".** The geometry and density of the second direction (8/12/18 px radii, 56 px rows, spaced uppercase labels, a 24 px section rhythm, a 15 px body), on a canvas that no longer reads clinical: neutrals between hue 60 and 70 in both branches, chroma ≤ 0.016, and a **grass** brand at OKLCH 146 — the warmest green that still reads as a different family from the mustard at 76 that means "expires today" (70° of separation).

2. **Colour is authored, not inherited.** Every colour token in `style.css` becomes an OKLCH literal. No token references Tailwind's `--color-*` palette: a palette refresh must not repaint the product, and a colour decision must be readable in one file.

3. **The token architecture keeps its names and gains four.** `surface*`, `ink*`, `line*`, `accent*`, `warn*` and `danger*` stay as they are, so no screen has to be rewritten to be repainted: 45 tokens become 46. `info*` (three tokens) is retired — it painted two screens, and it holds the region between the brand and the danger hue that this palette does not have room for. Added: **`--warn`**, the amber the "today" mark is drawn from, and **`--mark-fresh`, `--mark-today`, `--mark-expired`**, the only tokens whose value is allowed to differ *between* states — and even they are never drawn alone: every mark sits beside its word, because `docs/ux-criteria.md` §6 forbids a state signalled by colour only. The separation rule below exists so the colour can be *skimmed* without reading, not so it can stand in for the text. "Expires soon" is not a fourth colour: it is today's mark drawn as a 1.5 px ring, so the legend stays three colours wide and the step is carried by shape.

4. **The declared pair list is the contract.** 25 pairs — 17 at 4.5:1 and 8 at 3:1 — checked in both schemes, with the ratios below. A new colour relationship enters the palette by adding a pair, not by looking right. The list and its test land with the first redesigned screen; what ships *here* is `web/src/contrast.ts`, the instrument that produces these numbers (OKLCH → sRGB, the WCAG formula, Machado's dichromacy matrices, OKLab distance), because a table of ratios nobody can recompute is a claim rather than evidence.

5. **Hue marks an exception; lightness carries meaning.** A state mark stays ≥ 0.08 OKLab from the other two under protanopia, deuteranopia and tritanopia, and the pair stays ≥ 0.08 OKLab apart once the hue is removed entirely. That is why `--mark-fresh` is neutral: "nothing to do" is the absence of colour. Exceptions are what the page draws attention to, and the legend is skimmable for the ~8 % of men who cannot separate the green from the red. This is a redundancy rule on top of §6, never a replacement for it: the mark and its word are one control.

6. **One typeface: Figtree.** A variable OFL face, self-hosted as one 20 KB woff2 (latin, which covers `en` and `pt-BR`), `font-display: swap`, with a metric-matched system fallback. Display 680 at −0.024em, body 15 px at 1.6, tabular numerals everywhere a quantity or a date appears, and no second family. Sora was rejected as too technical for a household; Instrument Sans as too editorial at 30 KB. Both were prototyped on this palette and both are a font override away.

7. **The frame is fixed, so screens inherit it instead of inventing it.** The values below are the whole of it: a 4 px spacing base with one rhythm token, three surface radii plus the badge's own small one, line-first elevation with two shadow levels per scheme, three durations and two easings, and 44 px primary controls.

8. **The freeze list is untouched.** System/Light/Dark only, no accent picker, no per-origin palette, no high-contrast variant. Two branches are the whole surface, which is what makes the pair list finite.

9. **Iconography is geometry here and library elsewhere.** This direction draws no icon today (no set is installed, and D13 is stale). The geometry it requires of whichever set [#612](https://github.com/marcelorodrigo/freshguard/issues/612) chooses: a 24 px grid at 1.75 px stroke for 20 px optical size, sizes 16/20/24 only, round caps and joins to match the 8 px control radius, no filled icons, an icon never the sole carrier of a meaning (it sits beside its word), and the 44 px hit area owned by the control rather than the glyph. A set that cannot be drawn at 1.75 px is the wrong set for this direction.

## The palette

46 colour tokens; `oklch(L% C H)` is perceptual lightness, chroma and hue, so a token's place in its ramp is legible without a converter. Everything else in the layer (type, space, radius, shadow, motion) is in the frame table below.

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

Measured against the values above, in both branches. Nothing is declared that a screen may not legally compose, and nothing a screen does compose is left undeclared.

| Pair | Where | Min | Light | Dark |
| --- | --- | --- | --- | --- |
| `--ink` on `--surface` | body copy | 4.5 | 17.04 | 15.42 |
| `--ink-strong` on `--surface` | secondary paragraphs | 4.5 | 12.66 | 12.46 |
| `--ink-muted` on `--surface` | labels and meta | 4.5 | 8.14 | 9.59 |
| `--ink-subtle` on `--surface` | quiet meta, placeholders | 4.5 | 6.29 | 6.98 |
| `--ink` on `--surface-raised` | card and list text | 4.5 | 17.62 | 13.85 |
| `--ink-muted` on `--surface-muted` | text on a tinted row | 4.5 | 7.06 | 7.56 |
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

Two places where the list is deliberately short:

- **`--line` (the hairline) is not declared.** A divider between two rows identifies no control; forcing 3:1 on every separator paints a table like a grid. `--line-strong` is the control boundary and is declared at 3:1 against both the page and a card.
- **`--surface-sunken` carries no text.** `docs/ux-criteria.md` §2 allows nesting only in the order `surface` → `surface-raised` → `surface-muted` → `surface-inverse`, and sunken is outside it. It paints the well behind a skeleton, where no text sits; a surface that holds text uses `--surface-muted`.

## The state marks

Separation is measured after simulating each dichromacy, and again after removing the hue entirely (the greys at their own luminance, compared in OKLab). The bar is 0.08 — four just-noticeable steps — and it binds every pair, not only the adjacent ones.

| Scheme | Pair | Protanopia | Deuteranopia | Tritanopia | Greyscale |
| --- | --- | --- | --- | --- | --- |
| light | `--mark-fresh` vs `--mark-today` | 0.145 | 0.125 | 0.118 | 0.084 |
| light | `--mark-fresh` vs `--mark-expired` | 0.287 | 0.201 | 0.245 | 0.219 |
| light | `--mark-today` vs `--mark-expired` | 0.185 | 0.119 | 0.128 | 0.135 |
| dark | `--mark-fresh` vs `--mark-today` | 0.241 | 0.276 | 0.244 | 0.236 |
| dark | `--mark-fresh` vs `--mark-expired` | 0.086 | 0.171 | 0.203 | 0.129 |
| dark | `--mark-today` vs `--mark-expired` | 0.155 | 0.105 | 0.138 | 0.107 |

## The frame

| Group | Token | Value |
| --- | --- | --- |
| Type | `--font-sans` | `'Figtree', 'Figtree Fallback', ui-sans-serif, system-ui, -apple-system, 'Segoe UI', sans-serif` |
| Type | `--text-display` / `--text-stat` | 30 px / 32 px |
| Type | `--text-h1` / `--text-h2` / `--text-h3` | 23 / 18 / 15 px |
| Type | `--text-body` / `--text-small` / `--text-micro` | 15 / 13 / 11 px |
| Type | `--leading-tight` / `--leading-snug` / `--leading-body` / `--leading-small` | 1.12 / 1.28 / 1.6 / 1.42 |
| Type | `--weight-display` / `--weight-heading` / `--weight-label` | 680 / 620 / 560 |
| Type | `--tracking-display` / `--tracking-heading` / `--tracking-label` | −0.024em / −0.014em / 0.03em |
| Space | base / `--space-section` | 4 px / 24 px |
| Space | `--space-page` / `--space-gutter` / `--space-grid` / `--space-stack` / `--space-tight` | 16 / 16 / 10 / 14 / 8 px |
| Space | `--space-card` / `--space-row` / `--space-control` / `--space-button` / `--space-header` | 16 / 10 / 12 / 14 / 10 px |
| Space | `--page-max` | 1180 px |
| Shape | `--radius-control` / `--radius-container` / `--radius-sheet` / `--radius-badge` | 8 / 12 / 18 / 6 px |
| Shape | `--attention-edge` | 3 px, inset from the leading edge |
| Shape | `--shadow-raised` (light) | `0 1px 1px oklch(45% 0.02 70 / 0.05), 0 6px 16px -12px oklch(45% 0.02 70 / 0.2)` |
| Shape | `--shadow-sheet` (light) | `0 20px 40px -20px oklch(30% 0.03 70 / 0.34)` |
| Shape | `--shadow-raised` (dark) | `0 1px 2px oklch(8% 0.01 62 / 0.5), 0 8px 20px -14px oklch(8% 0.01 62 / 0.75)` |
| Shape | `--shadow-sheet` (dark) | `0 24px 48px -24px oklch(8% 0.01 62 / 0.85)` |
| Interaction | `--control-height` / `--control-height-small` / `--row-height` | 44 / 36 / 56 px |
| Interaction | `--focus-width` / `--focus-offset` | 2 px / 2 px, in `--accent-focus` |
| Motion | `--dur-fast` / `--dur-base` / `--dur-slow` | 100 / 160 / 220 ms |
| Motion | `--ease-standard` | `cubic-bezier(0.2, 0.7, 0.3, 1)` |
| Motion | `--ease-exit` | `cubic-bezier(0.4, 0, 0.9, 1)` |

Motion discipline is `docs/ux-criteria.md` §5, unchanged: every transform, scale or rotate behind `motion-safe:`, opacity and colour exempt, `scroll-behavior: smooth` banned, and no state carried by movement.

## Rejected

| Option | Why not |
| --- | --- |
| Harvest — cream paper, basil brand (OKLCH 124), soft radii | The warmest and the most tactile, but basil is 48° from the expiry mustard and 98° from danger: the two colours a household has to read at a glance sit closest to the brand, and the state legend has no three-hue solution at 3:1. |
| Stone & Ink — near-neutral page, plum accent (OKLCH 315) | The best hierarchy of the three: with almost no chroma on the page, plum appears only where the household acts. It is also the coldest, and it makes the identity rest entirely on type and space — the hardest thing to keep warm at 360 px. |
| Keeping emerald/slate | The replaced panel's palette. `emerald-600` sits at OKLCH hue 163, in the same family as the "fresh" reading — the slot the state marks cannot afford to give the brand — and it references Tailwind's palette, so a dependency bump repaints the product. |
| Teal brand (OKLCH 200) | The first pass of the chosen direction: crisp and functional, but on a kitchen tablet it read as clinical. Rejected on review of the prototype, not on measurement. |
| A green, teal or plum brand-coloured state dot | Measurement: no lightness ladder is left once the mark must also clear 3:1 against the page, and under dichromacy the hues collapse onto each other. |
| Two typefaces (one display, one text) | +15 KB on the wire for a contrast the weight axis already provides, and two metric-matched fallbacks to maintain. |

## Consequences

- Every screen repaints through tokens; no screen is edited for colour, and none may paint a raw colour (`style.test.ts` already enforces the second half).
- A palette change becomes a measurement job: once the pair test lands, it fails in both branches or the change is not done.
- State dots must use `--mark-*`. Painting a state with `--danger` or `--warn-ink` is the regression this ADR exists to prevent, and the pair list cannot catch it — the state-mark test is what does.
- The Android shell is unaffected: no colour crosses the bridge, and the WebView inherits both branches as it does today.
- `docs/REWRITE.md` gains D33. `docs/ux-criteria.md` §12 gains a pointer to this list, because a declared pair list with no home in code cannot be checked; §2 itself is untouched, since what that section says was already the contract this decision answers.
- Wire cost: 20 KB of font against the 30 MB binary budget. The three emerald ramps and the `info*` tokens leave the CSS bundle; the net bundle change is small and unmeasured until the implementation lands.
- [#612](https://github.com/marcelorodrigo/freshguard/issues/612) inherits a constraint on the icon set, not a set: §9 above is the test a candidate has to pass.

## Evidence

The three directions were built on one markup tree on a throwaway branch, which is deliberately not kept: a specification page and an attention-first dashboard per direction, at 320/360/390/1440, in both schemes and both locales, from one shared stylesheet that only differed by its token values. The screenshots and the comparison went into the ticket, where the direction was chosen.

That branch is provenance, not the measuring tool. What survives it is the instrument: every ratio above is recomputed from these very values by `web/src/contrast.ts`, which is why it ships with the decision rather than with the implementation.

What the measurement changed, stated plainly, because both are rules a future colour tweak can break:

- A brand-coloured "fresh" mark does not exist for a green brand at 3:1 (the green direction had no solution), so "fresh" is neutral and the ladder is fresh → today → expired.
- A hairline is not a boundary, so `--line` is not declared at 3:1 and `--line-strong` is.
