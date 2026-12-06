/** A row on Today, whichever read it came from: both surfaces are Batches. */
export interface TodayRow {
  id: string;
  item: { id: string; name: string };
  location: { id: string; name: string };
  expiresAt: string;
  quantity: number;
  kind: 'expired' | 'today' | 'soon';
}
