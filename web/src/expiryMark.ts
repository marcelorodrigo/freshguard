/** How a screen marks one expiry: the four states of ADR 0002, plus no stock. */
export type ExpiryMark = 'none' | 'expired' | 'today' | 'soon' | 'fresh';

/**
 * The mark's paint. "Soon" is the today mark as a ring, so the legend stays
 * three colours; an item with no stock takes the neutral fresh mark.
 */
export function expiryMarkClass(mark: ExpiryMark): string {
  switch (mark) {
    case 'expired':
      return 'bg-mark-expired';
    case 'today':
      return 'bg-mark-today';
    case 'soon':
      return 'border-[1.5px] border-mark-today';
    default:
      return 'bg-mark-fresh';
  }
}

/** The word or date tone that sits beside the mark; never colour on its own. */
export function expiryMarkTone(mark: ExpiryMark): string {
  if (mark === 'expired') {
    return 'text-danger';
  }
  if (mark === 'today' || mark === 'soon') {
    return 'text-warn-muted';
  }

  return 'text-ink-subtle';
}
