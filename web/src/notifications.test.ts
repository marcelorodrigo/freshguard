import { beforeEach, describe, expect, it, vi } from 'vitest';

import { getReminders, type Reminder } from './api';
import {
  DIGEST_DAYS,
  addDays,
  buildDigest,
  localDate,
  syncNotifications,
} from './notifications';

vi.mock('./api', async (importOriginal) => {
  const actual = await importOriginal<typeof import('./api')>();

  return { ...actual, getReminders: vi.fn() };
});

const getRemindersMock = vi.mocked(getReminders);

function reminder(
  expiresAt: string,
  item: string,
  location: string,
  quantity = 1,
): Reminder {
  return {
    id: `batch-${item}-${expiresAt}`,
    item: { id: `item-${item}`, name: item },
    location: { id: `loc-${location}`, name: location },
    expires_at: expiresAt,
    quantity,
  };
}

interface FakeShell {
  bridge: number;
  app: string;
  platform: string;
  capabilities: string[];
  call: ReturnType<typeof vi.fn>;
}

function installShell(overrides: Partial<FakeShell> = {}): FakeShell {
  const fake: FakeShell = {
    bridge: 1,
    app: '1.0.0',
    platform: 'android',
    capabilities: ['notifications'],
    call: vi.fn().mockResolvedValue('granted'),
    ...overrides,
  };

  Object.defineProperty(window, 'freshguardShell', {
    value: fake,
    configurable: true,
    writable: true,
  });

  return fake;
}

beforeEach(() => {
  Reflect.deleteProperty(window, 'freshguardShell');
  getRemindersMock.mockReset();
});

describe('localDate()', () => {
  it('is the device date, zero padded', () => {
    expect(localDate(new Date(2026, 0, 5, 23, 30))).toBe('2026-01-05');
    expect(localDate(new Date(2026, 11, 31, 0, 1))).toBe('2026-12-31');
  });
});

describe('addDays()', () => {
  it('crosses month and year boundaries', () => {
    expect(addDays('2026-01-30', 2)).toBe('2026-02-01');
    expect(addDays('2026-12-31', 1)).toBe('2027-01-01');
    expect(addDays('2026-02-28', 1)).toBe('2026-03-01');
  });

  it('handles a leap day', () => {
    expect(addDays('2028-02-28', 1)).toBe('2028-02-29');
  });
});

describe('buildDigest()', () => {
  it('groups rows into one day each, ordered by date', () => {
    const digest = buildDigest(
      [
        reminder('2026-02-02', 'Bread', 'Pantry', 2),
        reminder('2026-02-01', 'Milk', 'Fridge', 1),
        reminder('2026-02-01', 'Yogurt', 'Fridge', 3),
      ],
      '2026-02-01',
    );

    expect(digest.days.map((day) => day.date)).toEqual(['2026-02-01', '2026-02-02']);
    expect(digest.days[0]?.entries).toEqual([
      { item: 'Milk', location: 'Fridge', quantity: 1 },
      { item: 'Yogurt', location: 'Fridge', quantity: 3 },
    ]);
    expect(digest.days[1]?.entries).toEqual([
      { item: 'Bread', location: 'Pantry', quantity: 2 },
    ]);
  });

  it('keeps today and the last day of the horizon', () => {
    const today = '2026-02-01';
    const last = addDays(today, DIGEST_DAYS - 1);

    const digest = buildDigest(
      [reminder(today, 'Milk', 'Fridge'), reminder(last, 'Bread', 'Pantry')],
      today,
    );

    expect(digest.days).toHaveLength(2);
  });

  it('drops rows beyond the horizon and rows already expired', () => {
    const today = '2026-02-01';
    const beyond = addDays(today, DIGEST_DAYS);

    const digest = buildDigest(
      [
        reminder(addDays(today, -1), 'Old', 'Fridge'),
        reminder(beyond, 'Future', 'Pantry'),
        reminder(today, 'Milk', 'Fridge'),
      ],
      today,
    );

    expect(digest.days.map((day) => day.date)).toEqual([today]);
  });

  it('writes no day at all for a household with nothing expiring', () => {
    expect(buildDigest([], '2026-02-01')).toEqual({ days: [] });
  });

  it('honours a shorter horizon', () => {
    const digest = buildDigest(
      [reminder('2026-02-01', 'Milk', 'Fridge'), reminder('2026-02-03', 'Bread', 'Pantry')],
      '2026-02-01',
      2,
    );

    expect(digest.days.map((day) => day.date)).toEqual(['2026-02-01']);
  });
});

describe('syncNotifications()', () => {
  it('hands the digest to the shell and reports granted', async () => {
    const fake = installShell();
    getRemindersMock.mockResolvedValue([reminder('2026-02-01', 'Milk', 'Fridge', 2)]);

    const outcome = await syncNotifications('2026-02-01');

    expect(outcome).toBe('granted');
    expect(fake.call).toHaveBeenCalledWith('scheduleNotifications', {
      days: [
        {
          date: '2026-02-01',
          entries: [{ item: 'Milk', location: 'Fridge', quantity: 2 }],
        },
      ],
    });
  });

  it('reports denied when the permission was refused', async () => {
    installShell({ call: vi.fn().mockResolvedValue('denied') });
    getRemindersMock.mockResolvedValue([]);

    expect(await syncNotifications('2026-02-01')).toBe('denied');
  });

  it('does nothing in a browser', async () => {
    getRemindersMock.mockResolvedValue([]);

    expect(await syncNotifications('2026-02-01')).toBe('unavailable');
    expect(getRemindersMock).not.toHaveBeenCalled();
  });

  it('does nothing when the shell has no notifications capability', async () => {
    installShell({ capabilities: [] });
    getRemindersMock.mockResolvedValue([]);

    expect(await syncNotifications('2026-02-01')).toBe('unavailable');
    expect(getRemindersMock).not.toHaveBeenCalled();
  });

  it('survives a refused bridge call', async () => {
    installShell({ call: vi.fn().mockRejectedValue(new Error('unknown_method')) });
    getRemindersMock.mockResolvedValue([]);

    expect(await syncNotifications('2026-02-01')).toBe('unavailable');
  });

  it('survives an unreachable server', async () => {
    installShell();
    getRemindersMock.mockRejectedValue(new Error('offline'));

    expect(await syncNotifications('2026-02-01')).toBe('unavailable');
  });
});
