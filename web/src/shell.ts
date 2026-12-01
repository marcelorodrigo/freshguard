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

/**
 * True when a shell is present but its bridge is older than this build needs —
 * an installed app that has not taken the update. A plain browser is not
 * outdated: it degrades instead.
 */
export function outdated(): boolean {
  const current = shell();
  return current !== null && current.bridge < BRIDGE_VERSION;
}
