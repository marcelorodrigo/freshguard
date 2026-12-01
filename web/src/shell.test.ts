import { mkdirSync, writeFileSync } from 'node:fs';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

import { afterEach, describe, expect, it, vi } from 'vitest';

import {
  BRIDGE_VERSION,
  NOTIFICATIONS,
  has,
  outdated,
  scheduleNotifications,
  shell,
} from './shell';

/**
 * The bridge wire contract, written here and asserted by
 * `mobile/android/app/src/test/java/app/freshguard/shell/ShellBridgeTest.kt`.
 *
 * Neither side invents an envelope: this file says what the native bridge must
 * answer, the Kotlin test proves it does. Regenerate with
 * `UPDATE_SHELL_FIXTURES=1 pnpm vitest run src/shell.test.ts`.
 */
const FIXTURE_PATH = resolve(
  dirname(fileURLToPath(import.meta.url)),
  '../../mobile/android/app/src/test/resources/shell/bridge.json',
);

const SHELL_OBJECT = {
  bridge: BRIDGE_VERSION,
  app: '9.9.9',
  platform: 'android',
  capabilities: [] as string[],
};

const ORIGIN = 'https://stock.example.com';

const WIRE_CASES = [
  {
    name: 'an unknown method answers an error instead of leaving a promise pending',
    message: JSON.stringify({ id: 'a1', method: 'nope' }),
    reply: JSON.stringify({ id: 'a1', error: 'unknown_method' }),
  },
  {
    name: 'a message with no method answers invalid_message',
    message: JSON.stringify({ id: 'a2' }),
    reply: JSON.stringify({ id: 'a2', error: 'invalid_message' }),
  },
  {
    name: 'a fire-and-forget call to an unknown method is never answered',
    message: JSON.stringify({ method: 'nope' }),
    reply: null,
  },
  {
    name: 'text that is not JSON is ignored',
    message: 'not json',
    reply: null,
  },
  {
    name: 'an array is not an envelope',
    message: '[]',
    reply: null,
  },
  {
    name: 'an empty message is ignored',
    message: '',
    reply: null,
  },
];

function install(value: unknown): void {
  Object.defineProperty(window, 'freshguardShell', {
    value,
    configurable: true,
    writable: true,
  });
}

afterEach(() => {
  Reflect.deleteProperty(window, 'freshguardShell');
});

describe('the fixture the Kotlin bridge asserts', () => {
  it('is the file the shell test writes', () => {
    const fixture = {
      shell: SHELL_OBJECT,
      origin: ORIGIN,
      cases: WIRE_CASES,
    };

    if (process.env['UPDATE_SHELL_FIXTURES'] === '1') {
      mkdirSync(dirname(FIXTURE_PATH), { recursive: true });
      writeFileSync(FIXTURE_PATH, `${JSON.stringify(fixture, null, 2)}\n`);
    }

    // The shape the Kotlin reader depends on.
    expect(fixture.shell.bridge).toBe(BRIDGE_VERSION);
    expect(typeof fixture.origin).toBe('string');
    for (const item of fixture.cases) {
      expect(typeof item.name).toBe('string');
      expect(typeof item.message).toBe('string');
      expect(item.reply === null || typeof item.reply === 'string').toBe(true);
    }
  });
});

describe('shell()', () => {
  it('is null in a plain browser', () => {
    expect(shell()).toBeNull();
    expect(has('notifications')).toBe(false);
    expect(outdated()).toBe(false);
  });

  it('reads the object the shell freezes on', () => {
    const call = (): Promise<string> => Promise.resolve('granted');
    install({ ...SHELL_OBJECT, call });

    expect(shell()).toMatchObject({
      bridge: BRIDGE_VERSION,
      app: '9.9.9',
      platform: 'android',
      capabilities: [],
    });
  });

  it('treats a bridge that is not a number as a browser', () => {
    install({ ...SHELL_OBJECT, bridge: '1' });

    expect(shell()).toBeNull();
    expect(has('notifications')).toBe(false);
  });

  it('treats capabilities that are not an array as a browser', () => {
    install({ ...SHELL_OBJECT, capabilities: 'notifications' });

    expect(shell()).toBeNull();
  });

  it('treats a non-object as a browser', () => {
    install('freshguard');

    expect(shell()).toBeNull();
  });
});

describe('has()', () => {
  it('is true only for a capability the shell lists', () => {
    install({ ...SHELL_OBJECT, capabilities: ['notifications'], call: () => Promise.resolve('granted') });

    expect(has('notifications')).toBe(true);
    expect(has('camera')).toBe(false);
    expect(has('')).toBe(false);
  });
});

describe('scheduleNotifications()', () => {
  const digest = {
    days: [
      {
        date: '2026-02-01',
        entries: [{ item: 'Milk', location: 'Fridge', quantity: 2 }],
      },
    ],
  };

  it('hands the digest over under the notifications method', async () => {
    const call = vi.fn().mockResolvedValue('granted');
    install({ ...SHELL_OBJECT, capabilities: [NOTIFICATIONS], call });

    await expect(scheduleNotifications(digest)).resolves.toBe('granted');
    expect(call).toHaveBeenCalledWith('scheduleNotifications', digest);
  });

  it('reads anything but granted as denied', async () => {
    install({
      ...SHELL_OBJECT,
      capabilities: [NOTIFICATIONS],
      call: vi.fn().mockResolvedValue('whatever'),
    });

    await expect(scheduleNotifications(digest)).resolves.toBe('denied');
  });

  it('refuses in a browser instead of pretending', async () => {
    await expect(scheduleNotifications(digest)).rejects.toThrow();
  });
});

describe('outdated()', () => {
  it('is true when the shell speaks an older bridge', () => {
    install({ ...SHELL_OBJECT, bridge: BRIDGE_VERSION - 1 });

    expect(outdated()).toBe(true);
  });

  it('is false on the current bridge', () => {
    install({ ...SHELL_OBJECT });

    expect(outdated()).toBe(false);
  });
});
