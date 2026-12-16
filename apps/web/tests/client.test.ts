import { afterEach, describe, expect, it, vi } from 'vitest';
import { ApiError, request, setUnauthorizedHandler, tokenStore } from '@/api/client';

afterEach(() => {
  vi.unstubAllGlobals();
  tokenStore.set(null);
});

describe('api client', () => {
  it('sends the bearer token and query, and parses JSON', async () => {
    tokenStore.set('abc');
    const fetchMock = vi.fn().mockResolvedValue(new Response(JSON.stringify({ ok: 1 }), { status: 200 }));
    vi.stubGlobal('fetch', fetchMock);

    await expect(request('GET', '/habits', { query: { date: '2026-06-10', skip: undefined } })).resolves.toEqual({ ok: 1 });
    const [url, init] = fetchMock.mock.calls[0]!;
    expect(String(url)).toContain('/api/habits?date=2026-06-10');
    expect(String(url)).not.toContain('skip');
    expect(init.headers.Authorization).toBe('Bearer abc');
  });

  it('surfaces field errors from the API', async () => {
    const body = { error: { code: 'VALIDATION_ERROR', message: 'Fix it', fields: { name: 'Required' } } };
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response(JSON.stringify(body), { status: 400 })));
    const err = await request<never>('POST', '/habits', { body: {} }).catch((e: ApiError) => e);
    expect(err).toBeInstanceOf(ApiError);
    expect(err.fields).toEqual({ name: 'Required' });
  });

  it('signs out on a 401 for an authenticated call', async () => {
    tokenStore.set('expired');
    const handler = vi.fn();
    setUnauthorizedHandler(handler);
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response('{}', { status: 401 })));
    await request('GET', '/auth/me').catch(() => undefined);
    expect(handler).toHaveBeenCalledOnce();
  });

  it('treats a gateway error as unreachable, like offline', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response('<html>Bad Gateway</html>', { status: 502 })));
    const err = await request<never>('GET', '/habits').catch((e: ApiError) => e);
    expect(err.isOffline).toBe(true);
    expect(err.code).toBe('UNREACHABLE');
  });

  it('reports a network failure as offline', async () => {
    vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new TypeError('Failed to fetch')));
    const err = await request<never>('GET', '/habits').catch((e: ApiError) => e);
    expect(err.isOffline).toBe(true);
  });
});
