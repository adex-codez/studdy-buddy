import { createRouter, memoryHistory } from '@solidjs/router';
import { fireEvent, render } from '@solidjs/testing-library';
import { flush } from 'solid-js';
import { afterEach, describe, expect, test, vi } from 'vitest';

import { AuthProvider } from '~/lib/auth';
import Login from './login';

const user = {
  id: 1,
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

type StubOptions = {
  login?: 'success' | 'invalid';
  providers?: { google: boolean; apple: boolean };
};

function stubAuth(options: StubOptions = {}) {
  const fetchMock = vi.fn(
    async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input);
      if (url.endsWith('/api/auth/session')) {
        return jsonResponse({ success: false, code: 'unauthorized' }, 401);
      }
      if (url.endsWith('/api/auth/providers')) {
        return jsonResponse({
          success: true,
          data: options.providers ?? { google: false, apple: false },
        });
      }
      if (url.endsWith('/api/auth/login') && init?.method === 'POST') {
        if (options.login === 'success') {
          return jsonResponse({ success: true, data: { user } });
        }

        return jsonResponse(
          {
            success: false,
            code: 'invalid_credentials',
            error: 'invalid email or password',
          },
          401,
        );
      }

      throw new Error(`unexpected fetch: ${url}`);
    },
  );

  vi.stubGlobal('fetch', fetchMock);

  return fetchMock;
}

function renderLogin(url = '/login') {
  const Router = createRouter({
    routes: [
      { path: '/', component: () => <div>home route</div> },
      { path: '/login', component: Login },
    ],
    history: memoryHistory(url),
    scrollRestoration: false,
  });

  return render(() => (
    <AuthProvider>
      <Router>{(props) => props.children}</Router>
    </AuthProvider>
  ));
}

describe('<Login />', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  test('validates fields before calling the API', async () => {
    const fetchMock = stubAuth();

    const { container, findByText } = renderLogin();
    await findByText('Welcome back');

    fireEvent.submit(container.querySelector('form')!);

    expect(await findByText('Enter your email address.')).toBeInTheDocument();
    expect(await findByText('Enter your password.')).toBeInTheDocument();
    expect(
      fetchMock.mock.calls.some(([url]) =>
        String(url).endsWith('/api/auth/login'),
      ),
    ).toBe(false);
  });

  test('signs in and navigates home', async () => {
    const fetchMock = stubAuth({ login: 'success' });

    const { container, findByText } = renderLogin();
    await findByText('Welcome back');

    fireEvent.input(container.querySelector('#email')!, {
      target: { value: 'ada@example.com' },
    });
    fireEvent.input(container.querySelector('#password')!, {
      target: { value: 'correct horse' },
    });
    flush();
    fireEvent.submit(container.querySelector('form')!);

    expect(await findByText('home route')).toBeInTheDocument();

    const loginCall = fetchMock.mock.calls.find(([url]) =>
      String(url).endsWith('/api/auth/login'),
    );
    expect(loginCall).toBeDefined();
    expect(JSON.parse(String(loginCall?.[1]?.body))).toEqual({
      email: 'ada@example.com',
      password: 'correct horse',
    });
  });

  test('shows the invalid credentials message', async () => {
    stubAuth({ login: 'invalid' });

    const { container, findByText } = renderLogin();
    await findByText('Welcome back');

    fireEvent.input(container.querySelector('#email')!, {
      target: { value: 'ada@example.com' },
    });
    fireEvent.input(container.querySelector('#password')!, {
      target: { value: 'wrong password' },
    });
    flush();
    fireEvent.submit(container.querySelector('form')!);

    expect(
      await findByText('That email and password combination is incorrect.'),
    ).toBeInTheDocument();
  });

  test('renders the providers that are configured', async () => {
    stubAuth({ providers: { google: true, apple: true } });

    const { findByRole } = renderLogin();

    expect(await findByRole('link', { name: /Google/ })).toHaveAttribute(
      'href',
      '/api/auth/oauth/google/start',
    );
    expect(await findByRole('link', { name: /Apple/ })).toHaveAttribute(
      'href',
      '/api/auth/oauth/apple/start',
    );
  });

  test('shows an OAuth callback error from the query string', async () => {
    stubAuth();

    const { findByText } = renderLogin('/login?error=invalid_state');

    expect(
      await findByText('That sign-in link expired. Please try again.'),
    ).toBeInTheDocument();
  });
});
