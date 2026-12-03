import { afterEach, describe, expect, it, vi } from 'vitest';

import {
  ApiError,
  completePasswordReset,
  consumeBatch,
  createBatch,
  createItem,
  createLocation,
  createUser,
  cursorOf,
  deleteBatch,
  deleteEach,
  deleteItem,
  deleteLocation,
  deleteUser,
  getHealth,
  getItem,
  getPasswordReset,
  getRecentlyExpired,
  listEveryPage,
  listItems,
  listLocations,
  listTags,
  listUsers,
  login,
  RESOURCE_MEDIA_TYPE,
  logout,
  lookupBarcode,
  searchItems,
  setUserPassword,
  updateBatch,
  updateItem,
  updateLocation,
  updateUser,
  type ExpiredBatch,
  UNTYPED_PROBLEM,
} from './api';

function jsonResponse(
  body: unknown,
  status = 200,
  contentType = 'application/json; charset=utf-8',
): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': contentType },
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
      '/api/health',
      expect.objectContaining({
        credentials: 'same-origin',
        headers: expect.objectContaining({ Accept: RESOURCE_MEDIA_TYPE }),
      }),
    );
  });

  it('turns a problem body into an ApiError', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue(
        jsonResponse(
          { type: '/problems/not-found', title: 'Not Found', status: 404 },
          404,
          'application/problem+json',
        ),
      ),
    );

    const failure = getHealth();

    await expect(failure).rejects.toBeInstanceOf(ApiError);
    await expect(failure).rejects.toMatchObject({
      status: 404,
      type: '/problems/not-found',
      message: 'Not Found',
    });
  });

  it('falls back to about:blank when the body is not a problem', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue(new Response('gateway down', { status: 502 })),
    );

    await expect(getHealth()).rejects.toMatchObject({
      status: 502,
      type: UNTYPED_PROBLEM,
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
      '/api/session',
      expect.objectContaining({
        method: 'POST',
        body: JSON.stringify({ email: 'm@example.com', password: 'secret' }),
        headers: expect.objectContaining({ 'Content-Type': RESOURCE_MEDIA_TYPE }),
      }),
    );
  });

  it('keeps validation rule tokens on the error', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue(
        jsonResponse(
          {
            type: '/problems/invalid-input',
            title: 'Invalid Input',
            status: 422,
            violations: [{ field: 'email', rule: 'required' }],
          },
          422,
          'application/problem+json',
        ),
      ),
    );

    await expect(login({ email: '', password: '' })).rejects.toMatchObject({
      status: 422,
      type: '/problems/invalid-input',
      violations: [{ field: 'email', rule: 'required' }],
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

describe('deleteEach', () => {
  const rows = [
    { id: 'item-1', name: 'Milk' },
    { id: 'item-2', name: 'Bread' },
    { id: 'item-3', name: 'Butter' },
  ];

  it('deletes every row one at a time and reports the total', async () => {
    const remove = vi.fn().mockResolvedValue(undefined);

    await expect(deleteEach(rows, remove)).resolves.toEqual({
      deleted: 3,
      failed: [],
    });
    expect(remove.mock.calls).toEqual([['item-1'], ['item-2'], ['item-3']]);
  });

  it('keeps going after a refusal and names the rows that stayed', async () => {
    const blocked = new ApiError(
      409,
      '/problems/location-has-batches',
      'Location Has Batches',
    );
    const remove = vi
      .fn()
      .mockResolvedValueOnce(undefined)
      .mockRejectedValueOnce(blocked)
      .mockResolvedValueOnce(undefined);

    const outcome = await deleteEach(rows, remove);

    expect(outcome.deleted).toBe(2);
    expect(outcome.failed).toEqual([
      { id: 'item-2', name: 'Bread', error: blocked },
    ]);
    expect(remove).toHaveBeenCalledTimes(3);
  });
});

describe('listItems', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('serializes filters into the collection query', async () => {
    const fetchMock = vi.fn().mockResolvedValue(
      jsonResponse({
        items: [],
        self: 'http://example.com/api/items?limit=10&sort=-quantity',
        first: 'http://example.com/api/items?limit=10&sort=-quantity',
        last: 'http://example.com/api/items?limit=10&sort=-quantity',
        query: { q: 'whole milk', sort: '-quantity' },
      }),
    );
    vi.stubGlobal('fetch', fetchMock);

    await listItems({ q: 'whole milk', sort: '-quantity', limit: 10, cursor: 'abc' });

    expect(fetchMock).toHaveBeenCalledWith(
      '/api/items?q=whole+milk&sort=-quantity&limit=10&cursor=abc',
      expect.objectContaining({ credentials: 'same-origin' }),
    );
  });

  it('carries a comma list and an explicit prefix', async () => {
    const body = {
      items: [],
      self: 'http://example.com/api/items?limit=10&sort=-quantity,name',
      first: 'http://example.com/api/items?limit=10&sort=-quantity,name',
      last: 'http://example.com/api/items?limit=10&sort=-quantity,name',
      query: { sort: '-quantity,name' },
    };
    // A Response body can be read once, so each call gets its own.
    const fetchMock = vi.fn().mockImplementation(async () => jsonResponse(body));
    vi.stubGlobal('fetch', fetchMock);

    await listItems({ sort: '-quantity,name' });
    await listItems({ sort: '+name' });

    expect(fetchMock).toHaveBeenNthCalledWith(
      1,
      '/api/items?sort=-quantity%2Cname',
      expect.objectContaining({ credentials: 'same-origin' }),
    );
    expect(fetchMock).toHaveBeenNthCalledWith(
      2,
      '/api/items?sort=%2Bname',
      expect.objectContaining({ credentials: 'same-origin' }),
    );
  });

  it('sends no page parameter the API no longer answers', async () => {
    const fetchMock = vi.fn().mockResolvedValue(
      jsonResponse({
        items: [],
        self: 'http://example.com/api/items?limit=10&sort=name',
        first: 'http://example.com/api/items?limit=10&sort=name',
        last: 'http://example.com/api/items?limit=10&sort=name',
        query: { sort: 'name' },
      }),
    );
    vi.stubGlobal('fetch', fetchMock);

    await listItems({});

    expect(fetchMock).toHaveBeenCalledWith(
      '/api/items',
      expect.objectContaining({ credentials: 'same-origin' }),
    );
  });
});

describe('listEveryPage', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('follows next until the collection ends', async () => {
    const fridge = { ...location };
    const freezer = { ...location, id: 'loc-2', name: 'Freezer' };
    const fetchMock = vi
      .fn()
      .mockResolvedValueOnce(
        jsonResponse({
          items: [fridge],
          self: 'http://example.com/api/locations?limit=100&sort=name',
          first: 'http://example.com/api/locations?limit=100&sort=name',
          next: 'http://example.com/api/locations?cursor=page2&limit=100&sort=name',
          last: 'http://example.com/api/locations?cursor=page2&limit=100&sort=name',
          query: { sort: 'name' },
        }),
      )
      .mockResolvedValueOnce(
        jsonResponse({
          items: [freezer],
          self: 'http://example.com/api/locations?cursor=page2&limit=100&sort=name',
          first: 'http://example.com/api/locations?limit=100&sort=name',
          prev: 'http://example.com/api/locations?cursor=back&limit=100&sort=name',
          last: 'http://example.com/api/locations?cursor=page2&limit=100&sort=name',
          query: { sort: 'name' },
        }),
      );
    vi.stubGlobal('fetch', fetchMock);

    const all = await listEveryPage((cursor) => listLocations({ limit: 100, cursor }));

    expect(all.map((entry) => entry.name)).toEqual(['Fridge', 'Freezer']);
    expect(fetchMock).toHaveBeenCalledTimes(2);
    expect(fetchMock).toHaveBeenLastCalledWith(
      '/api/locations?limit=100&cursor=page2',
      expect.objectContaining({ credentials: 'same-origin' }),
    );
  });
});

describe('cursorOf', () => {
  it('reads the cursor a page link carries', () => {
    expect(
      cursorOf('https://pantry.example.org/api/items?cursor=abc&limit=10&sort=name'),
    ).toBe('abc');
  });

  it('reads nothing from a link that carries no cursor', () => {
    expect(cursorOf('https://pantry.example.org/api/items?limit=10&sort=name')).toBeUndefined();
    expect(cursorOf(undefined)).toBeUndefined();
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
      '/api/items/id%20with%20space',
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
      '/api/items',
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
      '/api/items/' + item.id,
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
      '/api/items/' + item.id,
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
      '/api/items/item%20with%20space/batches',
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
      '/api/batches/batch%20with%20space',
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
      '/api/batches/batch-1',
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
        items: [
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
        self: 'http://example.com/api/locations?limit=100&sort=name',
        first: 'http://example.com/api/locations?limit=100&sort=name',
        last: 'http://example.com/api/locations?limit=100&sort=name',
        query: { sort: 'name' },
      }),
    );
    vi.stubGlobal('fetch', fetchMock);

    const page = await listLocations({ limit: 100, sort: 'name' });

    expect(fetchMock).toHaveBeenCalledWith(
      '/api/locations?sort=name&limit=100',
      expect.objectContaining({ credentials: 'same-origin' }),
    );
    expect(page.items).toHaveLength(1);
    expect(page.items[0]?.name).toBe('Fridge');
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
      '/api/locations',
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
      '/api/locations/loc%20with%20space',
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
      '/api/locations/loc-1',
      expect.objectContaining({ method: 'DELETE' }),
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
      '/api/search?q=whole+milk',
      expect.objectContaining({ credentials: 'same-origin' }),
    );
  });
});

describe('consumeBatch', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('posts an empty body to the consumptions sub-resource', async () => {
    const result = {
      item: { id: '0190a1b2-0000-7000-8000-000000000002', name: 'Whole milk' },
      batch: { id: '0190a1b2-0000-7000-8000-000000000003', quantity: 1 },
      deleted: false,
    };
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse(result));
    vi.stubGlobal('fetch', fetchMock);

    await expect(consumeBatch('batch id')).resolves.toEqual(result);
    expect(fetchMock).toHaveBeenCalledWith(
      '/api/batches/batch%20id/consumptions',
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
      '/api/dashboard/recently-expired',
      expect.objectContaining({ credentials: 'same-origin' }),
    );
  });
});

describe('people requests', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('lists users with the filters and decodes the page', async () => {
    const page = {
      items: [user],
      self: 'http://example.com/api/users?limit=10&sort=-email',
      first: 'http://example.com/api/users?limit=10&sort=-email',
      next: 'http://example.com/api/users?cursor=abc&limit=10&sort=-email',
      last: 'http://example.com/api/users?cursor=def&limit=10&sort=-email',
      query: { q: 'ana', sort: '-email' },
    };
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse(page));
    vi.stubGlobal('fetch', fetchMock);

    await expect(
      listUsers({ q: 'ana', sort: '-email', limit: 10 }),
    ).resolves.toEqual(page);

    expect(fetchMock).toHaveBeenCalledWith(
      '/api/users?q=ana&sort=-email&limit=10',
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
      '/api/users',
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
      `/api/users/${user.id}`,
      expect.objectContaining({
        method: 'PATCH',
        body: JSON.stringify({ name: 'Ana', password: 'temporary password' }),
      }),
    );
    expect(fetchMock).toHaveBeenNthCalledWith(
      2,
      `/api/users/${user.id}`,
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
      `/api/users/${user.id}/password`,
      expect.objectContaining({
        method: 'POST',
        body: JSON.stringify({ password: 'temporary password' }),
      }),
    );
    expect(fetchMock).toHaveBeenNthCalledWith(
      2,
      '/api/password-resets/abc123',
      expect.objectContaining({ credentials: 'same-origin' }),
    );
    expect(fetchMock).toHaveBeenNthCalledWith(
      3,
      '/api/password-resets/abc123',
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
        jsonResponse(
          { type: '/problems/not-found', title: 'Not Found', status: 404 },
          404,
          'application/problem+json',
        ),
      ),
    );

    await expect(getPasswordReset('used')).rejects.toMatchObject({
      status: 404,
      type: '/problems/not-found',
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
      '/api/barcode/3017620422003',
      expect.objectContaining({ credentials: 'same-origin' }),
    );
  });

  it('answers an unknown barcode as a not-found problem', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue(
        jsonResponse(
          { type: '/problems/not-found', title: 'Not Found', status: 404 },
          404,
          'application/problem+json',
        ),
      ),
    );

    await expect(lookupBarcode('00000000')).rejects.toMatchObject({
      status: 404,
      type: '/problems/not-found',
    });
  });
});
