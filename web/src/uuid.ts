/**
 * A UUIDv7 in the canonical text shape `internal/ids` writes. The create form
 * carries one so a retried save returns the original Item instead of a second
 * one (ADR 0005, decision 8): the time-ordered prefix keeps text order equal to
 * creation order, which is what every key in the database assumes.
 */
export function newUUIDv7(now: number = Date.now()): string {
  const bytes = new Uint8Array(16);
  crypto.getRandomValues(bytes);

  // The first 48 bits are the Unix millisecond clock, big-endian.
  let timestamp = now;
  for (let index = 5; index >= 0; index -= 1) {
    bytes[index] = timestamp % 256;
    timestamp = Math.floor(timestamp / 256);
  }

  bytes[6] = ((bytes[6] ?? 0) & 0x0f) | 0x70;
  bytes[8] = ((bytes[8] ?? 0) & 0x3f) | 0x80;

  const hex = Array.from(bytes, (byte) => byte.toString(16).padStart(2, '0')).join('');

  return [
    hex.slice(0, 8),
    hex.slice(8, 12),
    hex.slice(12, 16),
    hex.slice(16, 20),
    hex.slice(20, 32),
  ].join('-');
}
