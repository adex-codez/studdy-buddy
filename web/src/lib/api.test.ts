import { afterEach, describe, expect, test, vi } from 'vitest';

import {
  ApiError,
  getProviders,
  getSession,
  signIn,
  signOut,
  signUp,
} from './api';

const user = {
  id: 7,
  email: 'ada@example.com',
  displayName: 'Ada Lovelace',
  emailVerified: false,
  hasPassword: true,
};

function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'content-type': 'application/json' },
  });
}

function stubFetch(
  handler: (url: string, init?: RequestInit) => Response | Promise<Response>,
) {
  const fetchMock = vi.fn(
    async (input: RequestInfo | URL, init?: RequestInit) =>
      handler(String(input), init),
  );
  vi.stubGlobal('fetch', fetchMock);

  return fetchMock;
}

describe('auth api', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
    vi.unstubAllEnvs();
  });

  test('signIn posts JSON to the session endpoint', async () => {
    const fetchMock = stubFetch(() =>
      jsonResponse({ success: true, data: { user } }),
    );

    await expect(
      signIn({ email: 'ada@example.com', password: 'correct horse' }),
    ).resolves.toEqual(user);

    const [url, init] = fetchMock.mock.calls[0]!;
    expect(url).toBe('/api/auth/login');
    expect(init?.method).toBe('POST');
    expect(init?.credentials).toBe('same-origin');
    expect(init?.body).toBe(
      JSON.stringify({
        email: 'ada@example.com',
        password: 'correct horse',
      }),
    );
    expect(new Headers(init?.headers).get('Content-Type')).toBe(
      'application/json',
    );
  });

  test('signUp returns the created user', async () => {
    stubFetch(() => jsonResponse({ success: true, data: { user } }, 201));

    await expect(
      signUp({
        email: 'ada@example.com',
        password: 'correct horse',
        displayName: 'Ada Lovelace',
      }),
    ).resolves.toEqual(user);
  });

  test('a failure becomes an ApiError with code and fields', async () => {
    stubFetch(() =>
      jsonResponse(
        {
          success: false,
          code: 'validation_failed',
          error: 'validation failed',
          fields: { email: 'email is required' },
        },
        400,
      ),
    );

    const error = await signIn({ email: '', password: '' }).catch(
      (reason: unknown) => reason,
    );

    expect(error).toBeInstanceOf(ApiError);
    expect(error).toMatchObject({
      code: 'validation_failed',
      status: 400,
      fields: { email: 'email is required' },
    });
  });

  test('an unknown failure code becomes internal_error', async () => {
    stubFetch(() =>
      jsonResponse({ success: false, code: 'not_a_real_code' }, 500),
    );

    await expect(getProviders()).rejects.toMatchObject({
      code: 'internal_error',
      status: 500,
    });
  });

  test('getSession treats unauthorized as signed out', async () => {
    stubFetch(() =>
      jsonResponse({ success: false, code: 'unauthorized' }, 401),
    );

    await expect(getSession()).resolves.toBeNull();
  });

  test('getSession rethrows other failures', async () => {
    stubFetch(() =>
      jsonResponse({ success: false, code: 'internal_error' }, 500),
    );

    await expect(getSession()).rejects.toMatchObject({ code: 'internal_error' });
  });

  test('a transport failure becomes network_error', async () => {
    stubFetch(() => {
      throw new TypeError('fetch failed');
    });

    await expect(getProviders()).rejects.toMatchObject({
      code: 'network_error',
      status: 0,
    });
  });

  test('signOut posts without a body', async () => {
    const fetchMock = stubFetch(() =>
      jsonResponse({ success: true }, 200),
    );

    await expect(signOut()).resolves.toBeUndefined();

    const [url, init] = fetchMock.mock.calls[0]!;
    expect(url).toBe('/api/auth/logout');
    expect(init?.method).toBe('POST');
    expect(init?.body).toBeUndefined();
  });

  test('API calls and OAuth start share the web origin', async () => {
    vi.stubEnv('VITE_API_URL', 'http://localhost:8080');
    vi.resetModules();
    const api = await import('./api');
    const fetchMock = stubFetch(() =>
      jsonResponse({ success: true, data: { user } }),
    );

    await api.signIn({ email: 'ada@example.com', password: 'correct horse' });

    expect(fetchMock.mock.calls[0]![0]).toBe('/api/auth/login');
    expect(api.oauthStartUrl('google')).toBe('/api/auth/oauth/google/start');
  });
});
