/** The `YYYY-MM-DD` a date-only field carries, in the household's own zone. */
export function isoDate(date: Date): string {
  const year = date.getFullYear();
  const month = String(date.getMonth() + 1).padStart(2, '0');
  const day = String(date.getDate()).padStart(2, '0');
  return `${year}-${month}-${day}`;
}

/** Today plus `offset` days, for the three expiry shortcuts and the default. */
export function addDaysISO(offset: number, now: Date = new Date()): string {
  const date = new Date(now);
  date.setDate(date.getDate() + offset);
  return isoDate(date);
}

/** Whether a value is a real calendar date, not just the right shape. */
export function isISODate(value: string): boolean {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(value)) {
    return false;
  }

  const [year, month, day] = value.split('-').map(Number);
  const parsed = new Date(Date.UTC(year ?? 0, (month ?? 1) - 1, day ?? 1));

  return (
    parsed.getUTCFullYear() === year &&
    parsed.getUTCMonth() === (month ?? 1) - 1 &&
    parsed.getUTCDate() === day
  );
}
