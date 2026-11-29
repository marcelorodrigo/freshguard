import { afterEach, describe, expect, it, vi } from 'vitest';

import {
  ApiError,
  bulkDeleteItems,
  bulkDeleteLocations,
  completePasswordReset,
  consumeBatch,
  createBatch,
  createItem,
  createLocation,
  createUser,
  deleteBatch,
  deleteItem,
  deleteLocation,
  deleteUser,
  getHealth,
  getItem,
  getPasswordReset,
  getRecentlyExpired,
  listItems,
  listLocations,
  listTags,
  listUsers,
  login,
  logout,
  lookupBarcode,
  runMigration,
  searchItems,
  setUserPassword,
  updateBatch,
  updateItem,
  updateLocation,
  updateUser,
  type ExpiredBatch,
} from './api';

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json; charset=utf-8' },
  });
}

const user = {
  id: '0190a1b2-0000-7000-8000-000000000001',
  name: 'Marcelo',
  email: 'm@example.com',
  is_admin: true,
  must_reset: false,
  created_at: '2026-01-24T08:27:26Z',
  updated_at: '2026-01-24T08:27:26Z',
};

describe('getHealth', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('returns the health payload', async () => {
    const fetchMock = vi.fn().mockResolvedValue(
      jsonResponse({
        status: 'ok',
        version: '1.0.0',
        setup_required: true,
        time: '2026-01-24T08:27:26Z',
      }),
    );
    vi.stubGlobal('fetch', fetchMock);

    await expect(getHealth()).resolves.toEqual({
      status: 'ok',
      version: '1.0.0',
      setup_required: true,
      time: '2026-01-24T08:27:26Z',
    });

    expect(fetchMock).toHaveBeenCalledWith(
      '/api/v1/health',
      expect.objectContaining({ credentials: 'same-origin' }),
    );
  });

  it('turns the error envelope into an ApiError', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue(
        jsonResponse({ error: { code: 'not_found', message: 'no such endpoint' } }, 404),
      ),
    );

    const failure = getHealth();

    await expect(failure).rejects.toBeInstanceOf(ApiError);
    await expect(failure).rejects.toMatchObject({
      status: 404,
      code: 'not_found',
      message: 'no such endpoint',
    });
  });

  it('falls back to the status when the body is not the envelope', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue(new Response('gateway down', { status: 502 })),
    );

    await expect(getHealth()).rejects.toMatchObject({
      status: 502,
      code: 'unexpected',
    });
  });
});

describe('auth requests', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('posts the credentials and returns the signed-in user', async () => {
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse({ user }));
    vi.stubGlobal('fetch', fetchMock);

    await expect(login({ email: 'm@example.com', password: 'secret' })).resolves.toEqual({
      user,
    });

    expect(fetchMock).toHaveBeenCalledWith(
      '/api/v1/session',
      expect.objectContaining({
        method: 'POST',
        body: JSON.stringify({ email: 'm@example.com', password: 'secret' }),
        headers: expect.objectContaining({ 'Content-Type': 'application/json' }),
      }),
    );
  });

  it('keeps validation rule tokens on the error', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue(
        jsonResponse(
          {
            error: {
              code: 'invalid_input',
              message: 'invalid input',
              fields: { email: 'required' },
            },
          },
          422,
        ),
      ),
    );

    await expect(login({ email: '', password: '' })).rejects.toMatchObject({
      status: 422,
      code: 'invalid_input',
      fields: { email: 'required' },
    });
  });

  it('accepts the empty body of a 204 logout', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue(new Response(null, { status: 204 })),
    );

    await expect(logout()).resolves.toBeUndefined();
  });
});

describe('bulkDeleteItems', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('posts the ids and returns the deleted count', async () => {
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse({ deleted: 2 }));
    vi.stubGlobal('fetch', fetchMock);

    await expect(bulkDeleteItems(['a', 'b'])).resolves.toEqual({ deleted: 2 });
    expect(fetchMock).toHaveBeenCalledWith(
      '/api/v1/items/bulk-delete',
      expect.objectContaining({ method: 'POST', body: '{"ids":["a","b"]}' }),
    );
  });
});


describe('listItems', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('serializes filters into the collection query', async () => {
    const fetchMock = vi.fn().mockResolvedValue(
      jsonResponse({
        data: [],
        meta: { page: 2, per_page: 10, total: 0, pages: 0 },
      }),
    );
    vi.stubGlobal('fetch', fetchMock);

    await listItems({
      q: 'whole milk',
      sort: 'quantity',
      dir: 'desc',
      page: 2,
      per_page: 10,
    });

    expect(fetchMock).toHaveBeenCalledWith(
      '/api/v1/items?q=whole+milk&sort=quantity&dir=desc&page=2&per_page=10',
      expect.objectContaining({ credentials: 'same-origin' }),
    );
  });
});

describe('listTags', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('unwraps the data envelope', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue(
        jsonResponse({
          data: [{ id: 'tag-1', name: 'Dairy', item_count: 2 }],
        }),
      ),
    );

    await expect(listTags()).resolves.toEqual([
      { id: 'tag-1', name: 'Dairy', item_count: 2 },
    ]);
  });
});


const item = {
  id: '0190a1b2-0000-7000-8000-000000000002',
  name: 'Whole milk',
  barcode: '7891000100103',
  description: '1 L',
  tags: ['Dairy'],
  quantity: 0,
  earliest_expiration: '',
  batch_count: 0,
  created_at: '2026-01-24T08:27:26Z',
  updated_at: '2026-01-24T08:27:26Z',
};

describe('item requests', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('encodes the item id when reading a detail', async () => {
    const fetchMock = vi.fn().mockResolvedValue(
      jsonResponse({ ...item, batches: [] }),
    );
    vi.stubGlobal('fetch', fetchMock);

    await expect(getItem('id with space')).resolves.toMatchObject({
      id: item.id,
      batches: [],
    });
    expect(fetchMock).toHaveBeenCalledWith(
      '/api/v1/items/id%20with%20space',
      expect.objectContaining({ credentials: 'same-origin' }),
    );
  });

  it('posts an item and its tags', async () => {
    const fetchMock = vi.fn().mockResolvedValue(
      jsonResponse({ ...item, batches: [] }, 201),
    );
    vi.stubGlobal('fetch', fetchMock);

    await createItem({
      name: 'Whole milk',
      barcode: '7891000100103',
      description: '1 L',
      tags: ['Dairy'],
    });

    expect(fetchMock).toHaveBeenCalledWith(
      '/api/v1/items',
      expect.objectContaining({
        method: 'POST',
        body: JSON.stringify({
          name: 'Whole milk',
          barcode: '7891000100103',
          description: '1 L',
          tags: ['Dairy'],
        }),
      }),
    );
  });

  it('patches an item', async () => {
    const fetchMock = vi.fn().mockResolvedValue(
      jsonResponse({ ...item, batches: [] }),
    );
    vi.stubGlobal('fetch', fetchMock);

    await updateItem(item.id, { name: 'Milk', tags: ['Fridge'] });

    expect(fetchMock).toHaveBeenCalledWith(
      '/api/v1/items/' + item.id,
      expect.objectContaining({
        method: 'PATCH',
        body: '{"name":"Milk","tags":["Fridge"]}',
      }),
    );
  });

  it('accepts the empty body of a 204 delete', async () => {
    const fetchMock = vi
      .fn()
      .mockResolvedValue(new Response(null, { status: 204 }));
    vi.stubGlobal('fetch', fetchMock);

    await expect(deleteItem(item.id)).resolves.toBeUndefined();
    expect(fetchMock).toHaveBeenCalledWith(
      '/api/v1/items/' + item.id,
      expect.objectContaining({ method: 'DELETE' }),
    );
  });
});


const batch = {
  id: 'batch-1',
  item_id: 'item-1',
  location: { id: 'loc-1', name: 'Fridge' },
  expires_at: '2026-02-01',
  quantity: 2,
  created_at: '2026-01-24T08:27:26Z',
  updated_at: '2026-01-24T08:27:26Z',
};

describe('batch requests', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('posts a batch under its item', async () => {
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse(batch, 201));
    vi.stubGlobal('fetch', fetchMock);

    await expect(
      createBatch('item with space', {
        location_id: 'loc-1',
        expires_at: '2026-02-01',
        quantity: 2,
      }),
    ).resolves.toEqual(batch);

    expect(fetchMock).toHaveBeenCalledWith(
      '/api/v1/items/item%20with%20space/batches',
      expect.objectContaining({
        method: 'POST',
        body: '{"location_id":"loc-1","expires_at":"2026-02-01","quantity":2}',
      }),
    );
  });

  it('patches a batch by id', async () => {
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse(batch));
    vi.stubGlobal('fetch', fetchMock);

    await updateBatch('batch with space', { quantity: 3 });

    expect(fetchMock).toHaveBeenCalledWith(
      '/api/v1/batches/batch%20with%20space',
      expect.objectContaining({ method: 'PATCH', body: '{"quantity":3}' }),
    );
  });

  it('accepts the empty body of a 204 batch delete', async () => {
    const fetchMock = vi
      .fn()
      .mockResolvedValue(new Response(null, { status: 204 }));
    vi.stubGlobal('fetch', fetchMock);

    await expect(deleteBatch('batch-1')).resolves.toBeUndefined();
    expect(fetchMock).toHaveBeenCalledWith(
      '/api/v1/batches/batch-1',
      expect.objectContaining({ method: 'DELETE' }),
    );
  });
});

describe('listLocations', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('serializes the collection query and unwraps the page', async () => {
    const fetchMock = vi.fn().mockResolvedValue(
      jsonResponse({
        data: [
          {
            id: 'loc-1',
            name: 'Fridge',
            description: '',
            expiration_notify_days: 0,
            parent: null,
            batch_count: 2,
            created_at: '2026-01-24T08:27:26Z',
            updated_at: '2026-01-24T08:27:26Z',
          },
        ],
        meta: { page: 1, per_page: 100, total: 1, pages: 1 },
      }),
    );
    vi.stubGlobal('fetch', fetchMock);

    const page = await listLocations({ per_page: 100, sort: 'name' });

    expect(fetchMock).toHaveBeenCalledWith(
      '/api/v1/locations?sort=name&per_page=100',
      expect.objectContaining({ credentials: 'same-origin' }),
    );
    expect(page.data).toHaveLength(1);
    expect(page.data[0]?.name).toBe('Fridge');
  });
});

const location = {
  id: 'loc-1',
  name: 'Fridge',
  description: '',
  expiration_notify_days: 0,
  parent: null,
  batch_count: 0,
  created_at: '2026-01-24T08:27:26Z',
  updated_at: '2026-01-24T08:27:26Z',
};

describe('location writes', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('posts a location with its parent', async () => {
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse(location, 201));
    vi.stubGlobal('fetch', fetchMock);

    await createLocation({
      name: 'Fridge',
      description: 'Top shelf',
      expiration_notify_days: 3,
      parent_id: 'loc-kitchen',
    });

    expect(fetchMock).toHaveBeenCalledWith(
      '/api/v1/locations',
      expect.objectContaining({
        method: 'POST',
        body: '{"name":"Fridge","description":"Top shelf","expiration_notify_days":3,"parent_id":"loc-kitchen"}',
      }),
    );
  });

  it('patches a location and can clear its parent with null', async () => {
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse(location));
    vi.stubGlobal('fetch', fetchMock);

    await updateLocation('loc with space', { name: 'Fridge', parent_id: null });

    expect(fetchMock).toHaveBeenCalledWith(
      '/api/v1/locations/loc%20with%20space',
      expect.objectContaining({
        method: 'PATCH',
        body: '{"name":"Fridge","parent_id":null}',
      }),
    );
  });

  it('deletes one location', async () => {
    const fetchMock = vi
      .fn()
      .mockResolvedValue(new Response(null, { status: 204 }));
    vi.stubGlobal('fetch', fetchMock);

    await expect(deleteLocation('loc-1')).resolves.toBeUndefined();
    expect(fetchMock).toHaveBeenCalledWith(
      '/api/v1/locations/loc-1',
      expect.objectContaining({ method: 'DELETE' }),
    );
  });

  it('bulk deletes locations atomically', async () => {
    const fetchMock = vi
      .fn()
      .mockResolvedValue(jsonResponse({ deleted: 2 }));
    vi.stubGlobal('fetch', fetchMock);

    await expect(bulkDeleteLocations(['loc-1', 'loc-2'])).resolves.toEqual({
      deleted: 2,
    });
    expect(fetchMock).toHaveBeenCalledWith(
      '/api/v1/locations/bulk-delete',
      expect.objectContaining({
        method: 'POST',
        body: '{"ids":["loc-1","loc-2"]}',
      }),
    );
  });
});

describe('searchItems', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('sends the term and unwraps the data envelope', async () => {
    const result = {
      id: '0190a1b2-0000-7000-8000-000000000002',
      name: 'Whole milk',
      description: '1 L',
      batches: [
        {
          id: '0190a1b2-0000-7000-8000-000000000003',
          location: { id: 'loc-fridge', name: 'Fridge' },
          expires_at: '2026-02-01',
          quantity: 2,
        },
      ],
    };
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse({ data: [result] }));
    vi.stubGlobal('fetch', fetchMock);

    await expect(searchItems('whole milk')).resolves.toEqual([result]);
    expect(fetchMock).toHaveBeenCalledWith(
      '/api/v1/search?q=whole+milk',
      expect.objectContaining({ credentials: 'same-origin' }),
    );
  });
});

describe('consumeBatch', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('posts an empty body to the batch consume endpoint', async () => {
    const result = {
      item: { id: '0190a1b2-0000-7000-8000-000000000002', name: 'Whole milk' },
      batch: { id: '0190a1b2-0000-7000-8000-000000000003', quantity: 1 },
      deleted: false,
    };
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse(result));
    vi.stubGlobal('fetch', fetchMock);

    await expect(consumeBatch('batch id')).resolves.toEqual(result);
    expect(fetchMock).toHaveBeenCalledWith(
      '/api/v1/batches/batch%20id/consume',
      expect.objectContaining({ method: 'POST', credentials: 'same-origin' }),
    );
  });
});

describe('dashboard requests', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('returns the recently expired batches', async () => {
    const batch: ExpiredBatch = {
      id: 'batch-1',
      item_id: 'item-1',
      item: { id: 'item-1', name: 'Whole milk' },
      location: { id: 'loc-1', name: 'Fridge' },
      expires_at: '2026-01-20',
      quantity: 2,
      created_at: '2026-01-01T08:00:00Z',
      updated_at: '2026-01-01T08:00:00Z',
    };
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse({ data: [batch] }));
    vi.stubGlobal('fetch', fetchMock);

    await expect(getRecentlyExpired()).resolves.toEqual([batch]);
    expect(fetchMock).toHaveBeenCalledWith(
      '/api/v1/dashboard/recently-expired',
      expect.objectContaining({ credentials: 'same-origin' }),
    );
  });
});

describe('people requests', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('lists users with the filters and decodes the page', async () => {
    const fetchMock = vi.fn().mockResolvedValue(
      jsonResponse({
        data: [user],
        meta: { page: 2, per_page: 10, total: 11, pages: 2 },
      }),
    );
    vi.stubGlobal('fetch', fetchMock);

    await expect(
      listUsers({ q: 'ana', sort: 'email', dir: 'desc', page: 2, per_page: 10 }),
    ).resolves.toEqual({
      data: [user],
      meta: { page: 2, per_page: 10, total: 11, pages: 2 },
    });

    expect(fetchMock).toHaveBeenCalledWith(
      '/api/v1/users?q=ana&sort=email&dir=desc&page=2&per_page=10',
      expect.objectContaining({ credentials: 'same-origin' }),
    );
  });

  it('creates a user with the admin flag', async () => {
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse(user, 201));
    vi.stubGlobal('fetch', fetchMock);

    await expect(
      createUser({
        name: 'Marcelo',
        email: 'm@example.com',
        password: 'secret password',
        is_admin: true,
      }),
    ).resolves.toEqual(user);

    expect(fetchMock).toHaveBeenCalledWith(
      '/api/v1/users',
      expect.objectContaining({
        method: 'POST',
        body: JSON.stringify({
          name: 'Marcelo',
          email: 'm@example.com',
          password: 'secret password',
          is_admin: true,
        }),
      }),
    );
  });

  it('patches one user and deletes another', async () => {
    const fetchMock = vi
      .fn()
      .mockResolvedValueOnce(jsonResponse(user))
      .mockResolvedValueOnce(new Response(null, { status: 204 }));
    vi.stubGlobal('fetch', fetchMock);

    await updateUser(user.id, { name: 'Ana', password: 'temporary password' });
    await deleteUser(user.id);

    expect(fetchMock).toHaveBeenNthCalledWith(
      1,
      `/api/v1/users/${user.id}`,
      expect.objectContaining({
        method: 'PATCH',
        body: JSON.stringify({ name: 'Ana', password: 'temporary password' }),
      }),
    );
    expect(fetchMock).toHaveBeenNthCalledWith(
      2,
      `/api/v1/users/${user.id}`,
      expect.objectContaining({ method: 'DELETE' }),
    );
  });

  it('sets a temporary password and follows a reset link', async () => {
    const fetchMock = vi
      .fn()
      .mockResolvedValueOnce(new Response(null, { status: 204 }))
      .mockResolvedValueOnce(jsonResponse({ email: 'm@example.com' }))
      .mockResolvedValueOnce(new Response(null, { status: 204 }));
    vi.stubGlobal('fetch', fetchMock);

    await setUserPassword(user.id, 'temporary password');
    await expect(getPasswordReset('abc123')).resolves.toEqual({ email: 'm@example.com' });
    await completePasswordReset('abc123', 'a chosen password');

    expect(fetchMock).toHaveBeenNthCalledWith(
      1,
      `/api/v1/users/${user.id}/password`,
      expect.objectContaining({
        method: 'POST',
        body: JSON.stringify({ password: 'temporary password' }),
      }),
    );
    expect(fetchMock).toHaveBeenNthCalledWith(
      2,
      '/api/v1/password-resets/abc123',
      expect.objectContaining({ credentials: 'same-origin' }),
    );
    expect(fetchMock).toHaveBeenNthCalledWith(
      3,
      '/api/v1/password-resets/abc123',
      expect.objectContaining({
        method: 'POST',
        body: JSON.stringify({ password: 'a chosen password' }),
      }),
    );
  });

  it('reports a used reset link as not found', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue(
        jsonResponse({ error: { code: 'not_found', message: 'no such resource' } }, 404),
      ),
    );

    await expect(getPasswordReset('used')).rejects.toMatchObject({
      status: 404,
      code: 'not_found',
    });
  });
});


describe('lookupBarcode', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('requests the encoded code and returns the product fields', async () => {
    const fetchMock = vi.fn().mockResolvedValue(
      jsonResponse({
        status: 'success',
        name: 'Nutella',
        description: 'Hazelnut spread',
        tags: ['spreads'],
      }),
    );
    vi.stubGlobal('fetch', fetchMock);

    await expect(lookupBarcode('3017620422003')).resolves.toEqual({
      status: 'success',
      name: 'Nutella',
      description: 'Hazelnut spread',
      tags: ['spreads'],
    });

    expect(fetchMock).toHaveBeenCalledWith(
      '/api/v1/barcode/3017620422003',
      expect.objectContaining({ credentials: 'same-origin' }),
    );
  });

  it('returns the not-found status as a successful response', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue(jsonResponse({ status: 'not_found' })),
    );

    await expect(lookupBarcode('00000000')).resolves.toEqual({ status: 'not_found' });
  });
});

describe('runMigration', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  const report = {
    dry_run: true,
    ok: true,
    tables: [],
    quantity: { checked: 0, mismatched: 0 },
    orphans: [],
    locations: [],
    repairs: [],
    accounts: null,
  };

  const database = {
    kind: 'mysql' as const,
    host: 'db.internal',
    port: 3306,
    database: 'freshguard',
    username: 'freshguard',
    password: 's3cret-passphrase',
  };

  function stubReport(): ReturnType<typeof vi.fn> {
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse(report));
    vi.stubGlobal('fetch', fetchMock);
    return fetchMock;
  }

  function sentForm(fetchMock: ReturnType<typeof vi.fn>): FormData {
    const init = fetchMock.mock.calls[0]?.[1] as RequestInit | undefined;
    const body = init?.body;
    if (!(body instanceof FormData)) {
      throw new Error(`body is ${String(body)}, want a FormData`);
    }
    return body;
  }

  function file(name: string): File {
    return new File(['{}'], name, { type: 'application/json' });
  }

  it('posts a database source as JSON', async () => {
    const fetchMock = stubReport();

    await expect(runMigration(true, { database })).resolves.toEqual(report);

    expect(fetchMock).toHaveBeenCalledWith(
      '/api/v1/migration',
      expect.objectContaining({
        method: 'POST',
        headers: expect.objectContaining({ 'Content-Type': 'application/json' }),
        body: JSON.stringify({ dry_run: true, source: database }),
      }),
    );
  });

  it('uploads a single zip as the archive part', async () => {
    const fetchMock = stubReport();

    await expect(
      runMigration(true, { files: [new File(['zip'], 'export.zip')] }),
    ).resolves.toEqual(report);

    const form = sentForm(fetchMock);
    expect(form.get('dry_run')).toBe('true');
    expect((form.get('archive') as File).name).toBe('export.zip');
    expect(form.get('users')).toBeNull();
  });

  it('uploads the five export files as their own parts', async () => {
    const fetchMock = stubReport();
    const files = [
      'manifest.json',
      'users.json',
      'locations.json',
      'items.json',
      'batches.json',
    ].map((name) => file(name));

    await runMigration(false, { files });

    const form = sentForm(fetchMock);
    expect(form.get('dry_run')).toBe('false');
    expect(form.get('archive')).toBeNull();
    for (const name of ['manifest', 'users', 'locations', 'items', 'batches']) {
      expect((form.get(name) as File).name).toBe(`${name}.json`);
    }
  });

  it('uploads a single named file as its part, not as the archive', async () => {
    const fetchMock = stubReport();

    await runMigration(true, { files: [file('users.json')] });

    const form = sentForm(fetchMock);
    expect((form.get('users') as File).name).toBe('users.json');
    expect(form.get('archive')).toBeNull();
  });

  it('sends nothing but the flag when there is no file', async () => {
    const fetchMock = stubReport();

    await runMigration(true, { files: [] });

    const form = sentForm(fetchMock);
    expect([...form.keys()]).toEqual(['dry_run']);
  });

  it('uploads only the parts that are present', async () => {
    const fetchMock = stubReport();

    await runMigration(true, { files: [file('manifest.json'), file('users.json')] });

    const form = sentForm(fetchMock);
    expect((form.get('users') as File).name).toBe('users.json');
    expect(form.get('batches')).toBeNull();
  });
});
