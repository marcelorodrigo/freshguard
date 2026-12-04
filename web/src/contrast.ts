/*
  Colour measurement for the token layer.

  `style.css` states what a colour is *for*; this module answers what a colour
  *measures*. It converts the declarations both schemes carry into sRGB, runs
  the WCAG contrast formula, simulates the three dichromacies and compares
  colours in OKLab, so a palette claim is a number rather than an opinion.

  Nothing here imports a library or touches the DOM: the checks that consume it
  are tests and a prototype runner, and the first implementation ticket reuses
  the same functions against `style.css` when the declared token pairs land.
*/

/** A colour in sRGB, each channel 0…1. */
export type Rgb = readonly [number, number, number];

/** The dichromacies a colour language has to survive. */
export type Cvd = 'protanopia' | 'deuteranopia' | 'tritanopia';

/**
 * Machado, Oliveira & Fernandes (2009), severity 1.0, applied in *linear* sRGB.
 * Severity 1.0 is the full dichromacy rather than the more common 0.6
 * anomalous form: the palette should hold up for a reader with no cone
 * response at all, and a palette that passes 1.0 passes every lesser degree.
 */
const CVD_MATRICES: Record<Cvd, readonly [Rgb, Rgb, Rgb]> = {
  protanopia: [
    [0.152286, 1.052583, -0.204868],
    [0.114503, 0.786281, 0.099216],
    [-0.003882, -0.048116, 1.051998],
  ],
  deuteranopia: [
    [0.367322, 0.860646, -0.227968],
    [0.280085, 0.672501, 0.047413],
    [-0.01182, 0.04294, 0.968881],
  ],
  tritanopia: [
    [1.255528, -0.076749, -0.178779],
    [-0.078411, 0.930809, 0.147602],
    [0.004733, 0.691367, 0.3039],
  ],
};

/** The three lists a colour-vision simulation is run over. */
export const CVD_TYPES: readonly Cvd[] = ['protanopia', 'deuteranopia', 'tritanopia'];

const clamp01 = (value: number): number => (value < 0 ? 0 : value > 1 ? 1 : value);

/** sRGB transfer function, both directions. */
const encode = (linear: number): number =>
  linear <= 0.0031308 ? 12.92 * linear : 1.055 * linear ** (1 / 2.4) - 0.055;

const decode = (encoded: number): number =>
  encoded <= 0.04045 ? encoded / 12.92 : ((encoded + 0.055) / 1.055) ** 2.4;

/**
 * OKLCH to sRGB through Björn Ottosson's OKLab.
 *
 * Out-of-gamut components are clamped rather than rejected: a palette is
 * authored by eye in OKLCH, and a slightly clipped highlight is a design
 * decision, not an error. `parseColour` returns the clamped channels, which is
 * what every measurement afterwards should use.
 */
export function oklchToRgb(lightness: number, chroma: number, hue: number): Rgb {
  const radians = (hue * Math.PI) / 180;
  const a = chroma * Math.cos(radians);
  const b = chroma * Math.sin(radians);

  const l = (lightness + 0.3963377774 * a + 0.2158037573 * b) ** 3;
  const m = (lightness - 0.1055613458 * a - 0.0638541728 * b) ** 3;
  const s = (lightness - 0.0894841775 * a - 1.291485548 * b) ** 3;

  return [
    clamp01(encode(4.0767416621 * l - 3.3077115913 * m + 0.2309699292 * s)),
    clamp01(encode(-1.2684380046 * l + 2.6097574011 * m - 0.3413193965 * s)),
    clamp01(encode(-0.0041960863 * l - 0.7034186147 * m + 1.707614701 * s)),
  ];
}

/** OKLCH to RGBA from a hex literal, so `#fff` and `oklch(…)` are interchangeable. */
function hexToRgb(value: string): Rgb {
  const digits = value.slice(1);
  const pairs =
    digits.length === 3
      ? [...digits].map((digit) => `${digit}${digit}`)
      : digits.length === 6
        ? [digits.slice(0, 2), digits.slice(2, 4), digits.slice(4, 6)]
        : null;
  if (pairs === null) throw new Error(`parse colour: unsupported hex "${value}"`);
  return [
    parseInt(pairs[0] ?? '00', 16) / 255,
    parseInt(pairs[1] ?? '00', 16) / 255,
    parseInt(pairs[2] ?? '00', 16) / 255,
  ];
}

/** `oklch(48% 0.11 122)` — a percentage or 0…1 lightness — or a hex literal. */
const OKLCH = /^oklch\(\s*([\d.]+)(%?)\s+([\d.]+)\s+([\d.]+)\s*(?:\/\s*[\d.]+%?\s*)?\)$/;

export function parseColour(value: string): Rgb {
  const text = value.trim();
  if (text.startsWith('#')) return hexToRgb(text);
  const match = OKLCH.exec(text);
  if (match === null) throw new Error(`parse colour: unsupported value "${value}"`);
  const raw = Number(match[1]);
  const lightness = match[2] === '%' ? raw / 100 : raw;
  return oklchToRgb(lightness, Number(match[3]), Number(match[4]));
}

/** A hex literal for a swatch list, rounded the way a stylesheet would print it. */
export function rgbToHex(rgb: Rgb): string {
  return `#${rgb.map((channel) => Math.round(clamp01(channel) * 255).toString(16).padStart(2, '0')).join('')}`;
}

/** WCAG 2.x relative luminance, from the *encoded* sRGB channels. */
export function relativeLuminance(rgb: Rgb): number {
  const [r, g, b] = rgb.map(decode) as [number, number, number];
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

const asRgb = (colour: Rgb | string): Rgb => (typeof colour === 'string' ? parseColour(colour) : colour);

/** WCAG 2.x contrast ratio: 1 for equal colours, 21 for black against white. */
export function contrastRatio(first: Rgb | string, second: Rgb | string): number {
  const a = relativeLuminance(asRgb(first));
  const b = relativeLuminance(asRgb(second));
  const [lighter, darker] = a > b ? [a, b] : [b, a];
  return (lighter + 0.05) / (darker + 0.05);
}

/** How one dichromat sees a colour. */
export function simulateCvd(colour: Rgb | string, type: Cvd): Rgb {
  const [r, g, b] = asRgb(colour).map(decode) as [number, number, number];
  const [rowR, rowG, rowB] = CVD_MATRICES[type];
  const channel = (row: Rgb): number => encode(clamp01(row[0] * r + row[1] * g + row[2] * b));
  return [channel(rowR), channel(rowG), channel(rowB)];
}

/**
 * The colour as a grey of its own WCAG luminance, so shape, weight and
 * lightness can be judged with hue taken away. The grey is an *encoded* sRGB
 * channel, so it has to be transferred back out of linear light.
 */
export function desaturate(colour: Rgb | string): Rgb {
  const grey = encode(relativeLuminance(asRgb(colour)));
  return [grey, grey, grey];
}

/** OKLab, for distances that match how far apart two colours look. */
export function oklab(colour: Rgb | string): Rgb {
  const [r, g, b] = asRgb(colour).map(decode) as [number, number, number];
  const l = Math.cbrt(0.4122214708 * r + 0.5363325363 * g + 0.0514459929 * b);
  const m = Math.cbrt(0.2119034982 * r + 0.6806995451 * g + 0.1073969566 * b);
  const s = Math.cbrt(0.0883024619 * r + 0.2817188376 * g + 0.6299787005 * b);
  return [
    0.2104542553 * l + 0.793617785 * m - 0.0040720468 * s,
    1.9779984951 * l - 2.428592205 * m + 0.4505937099 * s,
    0.0259040371 * l + 0.7827717662 * m - 0.808675766 * s,
  ];
}

/** How far apart two colours look: 0 for identical, ≈0.02 at a just-noticeable step. */
export function oklabDistance(first: Rgb | string, second: Rgb | string): number {
  const a = oklab(first);
  const b = oklab(second);
  return Math.hypot(a[0] - b[0], a[1] - b[1], a[2] - b[2]);
}

/** OKLCH light-ness and hue of an sRGB colour, for the separation checks. */
export function oklchOf(colour: Rgb | string): { lightness: number; chroma: number; hue: number } {
  const [l, a, b] = oklab(colour);
  const chroma = Math.hypot(a, b);
  const hue = ((Math.atan2(b, a) * 180) / Math.PI + 360) % 360;
  return { lightness: l, chroma, hue };
}

/** The smallest signed arc between two hues, in degrees. */
export function hueDistance(first: number, second: number): number {
  const arc = Math.abs(first - second) % 360;
  return arc > 180 ? 360 - arc : arc;
}

const DECLARATION = /(--[a-z0-9-]+)\s*:\s*([^;{}]+);/g;
const VAR_REFERENCE = /^var\(\s*(--[a-z0-9-]+)\s*(?:,\s*([^)]+))?\)$/;

/** The two branches a token sheet declares, keeping the raw values in order. */
export interface TokenSheet {
  light: Record<string, string>;
  dark: Record<string, string>;
}

/**
 * The declarations of a sheet's `:root` block and its `.dark` block, with
 * every `var()` reference resolved. A value that is still not a colour after
 * resolution is an error: a typo in a token name is exactly the failure this
 * has to catch, and `style.css` itself is authored as a chain of references.
 */
export function parseTokens(css: string): TokenSheet {
  const light: Record<string, string> = {};
  const dark: Record<string, string> = {};

  const blocks = [...css.matchAll(/([^{}]+)\{([^{}]*)\}/g)];
  for (const [, selectors = '', body = ''] of blocks) {
    const isDark = /(^|,)\s*\.dark\b/.test(selectors);
    const target = isDark ? dark : light;
    for (const [, name = '', value = ''] of body.matchAll(DECLARATION)) {
      target[name] = value.trim();
    }
  }

  /**
   * A branch sees its own declarations first and the other branch second: a
   * dark branch that only overrides `--surface` still resolves `--ink`, and a
   * branch that references a token neither declares is a typo, not a hole.
   */
  const resolveIn = (sheet: Record<string, string>, other: Record<string, string>) => {
    const resolve = (name: string, seen: readonly string[]): string => {
      if (seen.includes(name)) throw new Error(`resolve token: cycle through ${name}`);
      const value = sheet[name] ?? other[name];
      if (value === undefined) throw new Error(`resolve token: ${name} is not declared`);
      const reference = VAR_REFERENCE.exec(value);
      if (reference === null) return value;
      const [, referenced = '', fallback] = reference;
      if (!(referenced in sheet) && !(referenced in other)) {
        if (fallback !== undefined) return fallback.trim();
        throw new Error(`resolve token: ${name} reads undeclared ${referenced}`);
      }
      return resolve(referenced, [...seen, name]);
    };
    return Object.fromEntries(Object.keys(sheet).map((name) => [name, resolve(name, [])]));
  };

  return {
    light: resolveIn(light, dark),
    dark: resolveIn({ ...light, ...dark }, light),
  };
}
