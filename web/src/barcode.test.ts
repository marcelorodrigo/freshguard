import { describe, expect, it } from 'vitest';

import { isValidBarcode, prefillFields } from './barcode';

describe('isValidBarcode', () => {
  it('accepts 8 to 14 digits', () => {
    expect(isValidBarcode('12345678')).toBe(true);
    expect(isValidBarcode('12345678901234')).toBe(true);
    expect(isValidBarcode(' 3017620422003 ')).toBe(true);
  });

  it('rejects anything else', () => {
    expect(isValidBarcode('')).toBe(false);
    expect(isValidBarcode('1234567')).toBe(false);
    expect(isValidBarcode('123456789012345')).toBe(false);
    expect(isValidBarcode('1234-5678')).toBe(false);
    expect(isValidBarcode('ABC12345')).toBe(false);
  });
});

describe('prefillFields', () => {
  it('fills name, description and tags when the form is empty', () => {
    expect(
      prefillFields(
        { name: '', description: '', tags: [] },
        {
          status: 'success',
          name: ' Nutella ',
          description: ' Hazelnut spread ',
          tags: ['spreads', 'breakfasts'],
        },
      ),
    ).toEqual({
      name: 'Nutella',
      description: 'Hazelnut spread',
      tags: ['spreads', 'breakfasts'],
    });
  });

  it('never overwrites a typed field', () => {
    expect(
      prefillFields(
        { name: 'Whole milk', description: '1 L', tags: ['dairy'] },
        {
          status: 'success',
          name: 'Nutella',
          description: 'Hazelnut spread',
          tags: ['spreads'],
        },
      ),
    ).toEqual({});
  });

  it('fills only the fields that are still empty', () => {
    expect(
      prefillFields(
        { name: 'Whole milk', description: ' ', tags: [] },
        {
          status: 'success',
          name: 'Nutella',
          description: 'Hazelnut spread',
          tags: ['spreads'],
        },
      ),
    ).toEqual({
      description: 'Hazelnut spread',
      tags: ['spreads'],
    });
  });

  it('ignores blank product values and deduplicates tags', () => {
    expect(
      prefillFields(
        { name: '', description: '', tags: [] },
        {
          status: 'success',
          name: '   ',
          description: '',
          tags: ['spreads', ' Spreads ', '', 'en:dairy'],
        },
      ),
    ).toEqual({ tags: ['spreads', 'en:dairy'] });
  });

  it('does nothing for a product with no fillable field', () => {
    expect(
      prefillFields(
        { name: '', description: '', tags: [] },
        { status: 'success', name: '', description: ' ', tags: [] },
      ),
    ).toEqual({});
  });
});
