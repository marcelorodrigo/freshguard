/**
 * Expiry reminders, as the Android shell needs them.
 *
 * The server computes *what* is expiring (`GET /api/v1/reminders`, one row per
 * batch inside its location's window); the SPA groups those rows into one
 * digest per day and hands the whole schedule to the phone, which owns the
 * alarm. There is no server job, no push and no token — the price is that the
 * horizon is only as fresh as the last app open, which for a household expiry
 * list is the right amount of correctness.
 */

import { getReminders, type Reminder } from './api';
import { shell } from './shell';

/** How many days ahead a digest is written. */
export const DIGEST_DAYS = 7;

/** The bridge method the shell exposes for this. */
export const SCHEDULE_METHOD = 'scheduleNotifications';

/** One line of a digest, named the way the notification says it. */
export interface DigestEntry {
  item: string;
  location: string;
  quantity: number;
}

/** One day's digest. */
export interface DigestDay {
  date: string;
  entries: DigestEntry[];
}

/** The whole schedule: replaced wholesale on every handover, never merged. */
export interface Digest {
  days: DigestDay[];
}

/** What a handover came to, so the profile screen can say when notifications are off. */
export type SyncOutcome = 'granted' | 'denied' | 'unavailable';

/** `YYYY-MM-DD` in the device's own zone, which is what "today" means here. */
export function localDate(date: Date = new Date()): string {
  const year = date.getFullYear();
  const month = String(date.getMonth() + 1).padStart(2, '0');
  const day = String(date.getDate()).padStart(2, '0');
  return `${year}-${month}-${day}`;
}

/** Adds whole days to a `YYYY-MM-DD` string without leaving UTC arithmetic. */
export function addDays(date: string, days: number): string {
  const parsed = new Date(`${date}T00:00:00Z`);
  parsed.setUTCDate(parsed.getUTCDate() + days);
  return parsed.toISOString().slice(0, 10);
}

/**
 * Groups the reminders into one digest per day, for the next [days] days.
 *
 * Rows outside the horizon are dropped: a location may notify a month ahead,
 * and a notification about something expiring in four weeks is noise. Days with
 * nothing expiring are not written at all, so a quiet week schedules no alarms.
 */
export function buildDigest(
  reminders: Reminder[],
  today: string,
  days: number = DIGEST_DAYS,
): Digest {
  const last = addDays(today, days - 1);
  const byDate = new Map<string, DigestEntry[]>();

  for (const reminder of reminders) {
    const date = reminder.expires_at;
    if (date < today || date > last) {
      continue;
    }

    const entries = byDate.get(date) ?? [];
    entries.push({
      item: reminder.item.name,
      location: reminder.location.name,
      quantity: reminder.quantity,
    });
    byDate.set(date, entries);
  }

  return {
    days: [...byDate.keys()]
      .sort()
      .map((date) => ({ date, entries: byDate.get(date) ?? [] })),
  };
}

/**
 * Reads what is expiring and hands the digest to the shell.
 *
 * Called on every load and on resume while the session is live. A browser has
 * no shell, so this answers `unavailable` and nothing is scheduled — the SPA
 * stays a plain web app.
 */
export async function syncNotifications(
  today: string = localDate(),
): Promise<SyncOutcome> {
  const current = shell();
  if (current === null || !current.capabilities.includes('notifications')) {
    return 'unavailable';
  }

  try {
    const digest = buildDigest(await getReminders(), today);
    const answer = await current.call(SCHEDULE_METHOD, digest);
    return answer === 'granted' ? 'granted' : 'denied';
  } catch {
    // A refused call, a dropped connection: nothing was scheduled, and the next
    // load tries again.
    return 'unavailable';
  }
}
