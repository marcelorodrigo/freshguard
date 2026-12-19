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

/** The three urgency buckets an alert row can be in. */
export type Urgency = TodayRow['kind'];

/** A bucket's tile count; `capped` means the read hit its API limit, so the count is a lower bound. */
export interface UrgencyCount {
  count: number;
  capped: boolean;
}

export type UrgencyCounts = Record<Urgency, UrgencyCount>;

/** The rows one location holds, in the order they arrived. */
export interface LocationGroup {
  id: string;
  name: string;
  rows: TodayRow[];
}

/** Groups Today's rows by location, keeping first-seen order. */
export function groupByLocation(rows: TodayRow[]): LocationGroup[] {
  const groups = new Map<string, LocationGroup>();

  for (const row of rows) {
    let group = groups.get(row.location.id);
    if (group === undefined) {
      group = { id: row.location.id, name: row.location.name, rows: [] };
      groups.set(row.location.id, group);
    }
    group.rows.push(row);
  }

  return [...groups.values()];
}

/** The row kind a batch's own expiry spells, the rule both consume surfaces share. */
export function rowKind(expiresAt: string, today: string = localDate()): TodayRow['kind'] {
  if (expiresAt < today) {
    return 'expired';
  }

  return expiresAt === today ? 'today' : 'soon';
}
