import { currentLocale, translate } from '@/i18n';
import type { ApiErrorBody } from './types';

/**
 * A failed API call. `fields` maps a form field to its problem so forms can
 * show the message beside the input that caused it.
 */
export class ApiError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    message: string,
    readonly fields: Record<string, string> = {},
  ) {
    super(message);
    this.name = 'ApiError';
  }

  /**
   * The request never reached the application: no network, or a gateway
   * answering for an API that is down or restarting. Check-ins in this state
   * are queued instead of rolled back.
   */
  get isOffline(): boolean {
    return this.code === 'OFFLINE' || this.code === 'UNREACHABLE';
  }
}

const TOKEN_KEY = 'habit-shaper.token';

export const tokenStore = {
  get(): string | null {
    try {
      return localStorage.getItem(TOKEN_KEY);
    } catch {
      return null;
    }
  },
  set(token: string | null): void {
    try {
      if (token) localStorage.setItem(TOKEN_KEY, token);
      else localStorage.removeItem(TOKEN_KEY);
    } catch {
      /* private mode: the session simply won't survive a reload */
    }
  },
};

let onUnauthorized: (() => void) | null = null;

/** Registered by the auth store so an expired token signs the user out everywhere. */
export function setUnauthorizedHandler(handler: () => void): void {
  onUnauthorized = handler;
}

type Query = Record<string, string | number | boolean | undefined | null>;

const REQUEST_TIMEOUT_MS = 15_000;

function timeoutSignal(ms: number): AbortSignal | undefined {
  if (typeof AbortSignal !== 'undefined' && 'timeout' in AbortSignal) return AbortSignal.timeout(ms);
  return undefined; // very old browsers: no timeout rather than no request
}

export async function request<T>(
  method: 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE',
  path: string,
  options: { body?: unknown; query?: Query } = {},
): Promise<T> {
  const url = new URL(`/api${path}`, window.location.origin);
  for (const [key, value] of Object.entries(options.query ?? {})) {
    if (value !== undefined && value !== null) url.searchParams.set(key, String(value));
  }

  // The server translates its error messages into this language.
  const headers: Record<string, string> = { Accept: 'application/json', 'Accept-Language': currentLocale() };
  const token = tokenStore.get();
  if (token) headers.Authorization = `Bearer ${token}`;
  if (options.body !== undefined) headers['Content-Type'] = 'application/json';

  let response: Response;
  try {
    response = await fetch(url, {
      method,
      headers,
      body: options.body === undefined ? undefined : JSON.stringify(options.body),
      // A request that hangs (a dead connection, a server that never answers)
      // is treated like being offline, so a check-in is queued instead of
      // leaving a spinner up indefinitely.
      signal: timeoutSignal(REQUEST_TIMEOUT_MS),
    });
  } catch {
    throw new ApiError(0, 'OFFLINE', translate('common.offlineError'));
  }

  if (response.status === 204) return undefined as T;

  // nginx answers 502/503/504 itself when the API is down or restarting.
  if (response.status === 502 || response.status === 503 || response.status === 504) {
    throw new ApiError(response.status, 'UNREACHABLE', translate('common.unreachable'));
  }

  const payload: unknown = await response.json().catch(() => null);
  if (!response.ok) {
    const err = (payload as ApiErrorBody | null)?.error;
    if (response.status === 401 && token) onUnauthorized?.();
    throw new ApiError(
      response.status,
      err?.code ?? 'INTERNAL_ERROR',
      err?.message ?? `Request failed (${response.status})`,
      err?.fields,
    );
  }
  return payload as T;
}

/** A user-facing message for any thrown value. */
export function messageOf(error: unknown): string {
  if (error instanceof ApiError) return error.message;
  if (error instanceof Error) return error.message;
  return translate('common.genericError');
}
