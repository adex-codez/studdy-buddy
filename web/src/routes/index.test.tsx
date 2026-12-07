import { fireEvent, render } from '@solidjs/testing-library';
import { flush } from 'solid-js';
import { afterEach, describe, expect, test, vi } from 'vitest';

import { AuthProvider } from '~/lib/auth';
import Home from './index';

const ada = {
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

function stubSession(user: unknown) {
  const fetchMock = vi.fn(
    async (input: RequestInfo | URL, init?: RequestInit) => {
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
      if (url.endsWith('/api/auth/logout') && init?.method === 'POST') {
        return jsonResponse({ success: true, data: null });
      }

      throw new Error(`unexpected fetch: ${url}`);
    },
  );

  vi.stubGlobal('fetch', fetchMock);

  return fetchMock;
}

function renderHome() {
  return render(() => (
    <AuthProvider>
      <Home />
    </AuthProvider>
  ));
}

describe('<Home />', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  test('offers sign-in and sign-up when signed out', async () => {
    stubSession(null);

    const { findByText } = renderHome();

    expect(await findByText('Create an account')).toBeInTheDocument();
    expect(await findByText('Sign in')).toBeInTheDocument();
  });

  test('shows the lesson grid for a signed-in user', async () => {
    stubSession(ada);

    const { findByText, findByRole } = renderHome();

    expect(await findByText('Your lessons')).toBeInTheDocument();
    expect(await findByText('Spanish Vocabulary')).toBeInTheDocument();
    expect(await findByText('Calculus II')).toBeInTheDocument();
    expect(
      await findByRole('button', {
        name: /Open account menu for Ada Lovelace/,
      }),
    ).toBeInTheDocument();
  });

  test('toggles between the lessons and the empty state', async () => {
    stubSession(ada);

    const { findByText, getByRole, queryByText } = renderHome();

    await findByText('Spanish Vocabulary');
    fireEvent.click(getByRole('button', { name: 'Empty' }));
    flush();

    expect(await findByText('Nothing on the shelf yet.')).toBeInTheDocument();
    expect(queryByText('Spanish Vocabulary')).toBeNull();
    expect(
      getByRole('button', { name: 'Empty' }),
    ).toHaveAttribute('aria-pressed', 'true');
  });

  test('adds a lesson from the empty state', async () => {
    stubSession(ada);

    const { findByLabelText, findByText, getByRole } = renderHome();

    await findByText('Spanish Vocabulary');
    fireEvent.click(getByRole('button', { name: 'Empty' }));
    flush();
    fireEvent.click(getByRole('button', { name: 'Create your first lesson' }));

    fireEvent.input(await findByLabelText('Lesson name'), {
      target: { value: 'Physics' },
    });
    flush();
    fireEvent.click(getByRole('button', { name: 'Add lesson' }));
    flush();

    expect(await findByText('Physics')).toBeInTheDocument();
    expect(await findByText(/7 lessons/)).toBeInTheDocument();
  });

  test('shows the display name and logs out from the user menu', async () => {
    const fetchMock = stubSession(ada);

    const { findByRole, findByText, getByRole } = renderHome();

    const trigger = await findByRole('button', {
      name: /Open account menu for Ada Lovelace/,
    });
    fireEvent.click(trigger);

    expect(await findByText('ada@example.com')).toBeInTheDocument();
    fireEvent.click(getByRole('menuitem', { name: 'Log out' }));

    expect(
      await findByText('Study, one lesson at a time.'),
    ).toBeInTheDocument();
    expect(
      fetchMock.mock.calls.some(([url]) =>
        String(url).endsWith('/api/auth/logout'),
      ),
    ).toBe(true);
  });
});
