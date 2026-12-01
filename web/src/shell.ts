/**
 * The Android shell's capability bridge, as the SPA sees it.
 *
 * The shell freezes `window.freshguardShell` at document start and only on the
 * server's own origin, so in a browser this module answers "there is no shell"
 * and every caller keeps working as a plain web app. No screen touches
 * `window.freshguardShell`: they ask `has()` first.
 */

/** The envelope generation this build knows how to speak. */
export const BRIDGE_VERSION = 1;

/** The capability that schedules expiry digests, when the shell offers it. */
export const NOTIFICATIONS = 'notifications';

/** The bridge method behind [NOTIFICATIONS]. */
export const SCHEDULE_METHOD = 'scheduleNotifications';

/** Exactly what the shell freezes onto `window.freshguardShell`. */
export interface FreshGuardShell {
  readonly bridge: number;
  readonly app: string;
  readonly platform: string;
  readonly capabilities: readonly string[];
  call(method: string, args?: unknown): Promise<string>;
}

/**
 * The shell, or null when this is a plain browser, an unsupported WebView, or a
 * page the shell deliberately left without a bridge (a login-wall hop).
 *
 * A garbled object reads as "no shell" rather than throwing: a half-built
 * bridge is a browser.
 */
export function shell(): FreshGuardShell | null {
  const candidate = (window as unknown as Record<string, unknown>)['freshguardShell'];
  if (typeof candidate !== 'object' || candidate === null) {
    return null;
  }

  const record = candidate as Record<string, unknown>;
  if (typeof record['bridge'] !== 'number') {
    return null;
  }
  if (!Array.isArray(record['capabilities'])) {
    return null;
  }

  return candidate as FreshGuardShell;
}

/** Whether the shell on this page offers `capability`. */
export function has(capability: string): boolean {
  const current = shell();
  return current !== null && current.capabilities.includes(capability);
}

/** One line of a digest, as the notification will say it. */
export interface ReminderDigestEntry {
  item: string;
  location: string;
  quantity: number;
}

/** One day's digest; a day with no entries is not sent at all. */
export interface ReminderDigestDay {
  date: string;
  entries: ReminderDigestEntry[];
}

/** The whole schedule, replaced wholesale on every handover. */
export interface ReminderDigest {
  days: ReminderDigestDay[];
}

/** The shell's answer: whether it may post the digests. */
export type NotificationAnswer = 'granted' | 'denied';

/**
 * Hands the phone a digest schedule.
 *
 * Call it only behind `has(NOTIFICATIONS)`: without the capability there is no
 * method to call, and a refusal throws rather than pretending.
 */
export async function scheduleNotifications(
  digest: ReminderDigest,
): Promise<NotificationAnswer> {
  const current = shell();
  if (current === null) {
    throw new Error('freshguard: no shell to schedule notifications with');
  }

  const answer = await current.call(SCHEDULE_METHOD, digest);
  return answer === 'granted' ? 'granted' : 'denied';
}

/**
 * True when a shell is present but its bridge is older than this build needs —
 * an installed app that has not taken the update. A plain browser is not
 * outdated: it degrades instead.
 */
export function outdated(): boolean {
  const current = shell();
  return current !== null && current.bridge < BRIDGE_VERSION;
}
