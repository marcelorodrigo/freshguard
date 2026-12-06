import { describe, expect, it } from 'vitest';

import { newUUIDv7 } from './uuid';

const CANONICAL = /^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/;

describe('newUUIDv7', () => {
  it('writes the canonical v7 shape', () => {
    expect(newUUIDv7()).toMatch(CANONICAL);
  });

  it('puts the millisecond clock in the first 48 bits', () => {
    const now = 1_767_225_600_123;
    const id = newUUIDv7(now);
    const stamp = Number.parseInt(id.slice(0, 8) + id.slice(9, 13), 16);

    expect(stamp).toBe(now);
  });

  it('does not repeat', () => {
    expect(newUUIDv7(1_767_225_600_123)).not.toBe(newUUIDv7(1_767_225_600_123));
  });
});
