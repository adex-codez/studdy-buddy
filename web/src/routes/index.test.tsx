import { render } from '@solidjs/testing-library';
import { afterEach, describe, expect, test, vi } from 'vitest';

import { AuthProvider } from '~/lib/auth';
import Home from './index';

function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'content-type': 'application/json' },
  });
}

function stubSession(user: unknown) {
  vi.stubGlobal(
    'fetch',
    vi.fn(async (input: RequestInfo | URL) => {
      const url = String(input);
      if (url.endsWith('/api/auth/session')) {
        return user
          ? jsonResponse({ success: true, data: { user } })
          : jsonResponse({ success: false, code: 'unauthorized' }, 401);
      }
      if (url.endsWith('/api/auth/providers')) {
        return jsonResponse({
          success: true,
          data: { google: false, apple: false },
        });
      }

      throw new Error(`unexpected fetch: ${url}`);
    }),
  );
}

describe('<Home />', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  test('offers sign-in and sign-up when signed out', async () => {
    stubSession(null);

    const { findByText } = render(() => (
      <AuthProvider>
        <Home />
      </AuthProvider>
    ));

    expect(await findByText('Create an account')).toBeInTheDocument();
    expect(await findByText('Sign in')).toBeInTheDocument();
  });

  test('greets the signed-in user', async () => {
    stubSession({
      id: 1,
      email: 'ada@example.com',
      displayName: 'Ada Lovelace',
      emailVerified: false,
      hasPassword: true,
    });

    const { findByText } = render(() => (
      <AuthProvider>
        <Home />
      </AuthProvider>
    ));

    expect(await findByText('Welcome, Ada Lovelace')).toBeInTheDocument();
    expect(await findByText('ada@example.com')).toBeInTheDocument();
  });
});
