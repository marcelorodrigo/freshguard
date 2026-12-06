import { localDate } from './notifications';

/** A row on Today, whichever read it came from: both surfaces are Batches. */
export interface TodayRow {
  id: string;
  item: { id: string; name: string };
  location: { id: string; name: string };
  expiresAt: string;
  quantity: number;
  kind: 'expired' | 'today' | 'soon';
}

/** The row kind a batch's own expiry spells, the rule both consume surfaces share. */
export function rowKind(expiresAt: string, today: string = localDate()): TodayRow['kind'] {
  if (expiresAt < today) {
    return 'expired';
  }

  return expiresAt === today ? 'today' : 'soon';
}
