import type { BarcodeLookup } from './api';

/** The fields the item form offers and the product data can fill. */
export interface ItemFields {
  name: string;
  description: string;
  tags: string[];
}

/** The subset of the product that can fill an empty form field. */
export interface Prefill {
  name?: string;
  description?: string;
  tags?: string[];
}

const BARCODE_PATTERN = /^\d{8,14}$/;

/** Mirrors the server rule so an invalid code never reaches the API. */
export function isValidBarcode(code: string): boolean {
  return BARCODE_PATTERN.test(code.trim());
}

/**
 * Picks only the fields that are empty and that the product can fill. The
 * legacy form never overwrote typed input, and the scanner follows it.
 */
export function prefillFields(
  current: ItemFields,
  product: BarcodeLookup,
): Prefill {
  const prefill: Prefill = {};

  const name = product.name?.trim() ?? '';
  if (current.name.trim() === '' && name !== '') {
    prefill.name = name;
  }

  const description = product.description?.trim() ?? '';
  if (current.description.trim() === '' && description !== '') {
    prefill.description = description;
  }

  if (current.tags.length === 0) {
    const tags = uniqueTags(product.tags ?? []);
    if (tags.length > 0) {
      prefill.tags = tags;
    }
  }

  return prefill;
}

function uniqueTags(tags: string[]): string[] {
  const seen = new Set<string>();
  const unique: string[] = [];

  for (const raw of tags) {
    const tag = raw.trim();
    const key = tag.toLowerCase();
    if (tag === '' || seen.has(key)) {
      continue;
    }
    seen.add(key);
    unique.push(tag);
  }

  return unique;
}
