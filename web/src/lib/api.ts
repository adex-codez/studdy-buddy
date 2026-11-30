import { isApiCode, type ApiCode } from './api-codes';

export type User = {
  id: number;
  email: string;
  displayName: string;
  emailVerified: boolean;
  hasPassword: boolean;
};

export type Providers = {
  google: boolean;
  apple: boolean;
};

export type OAuthProvider = 'google' | 'apple';

export type SignUpInput = {
  email: string;
  password: string;
  displayName: string;
};

export type SignInInput = {
  email: string;
  password: string;
};

type SuccessEnvelope<T> = {
  success: true;
  data: T;
};

type FailureEnvelope = {
  success: false;
  error?: string;
  code?: string;
  fields?: Record<string, string>;
};

type Envelope<T> = SuccessEnvelope<T> | FailureEnvelope;

type SessionPayload = {
  user: User;
};

export class ApiError extends Error {
  readonly code: ApiCode | 'network_error';
  readonly status: number;
  readonly fields: Record<string, string>;

  constructor(
    code: ApiCode | 'network_error',
    status: number,
    message: string,
    fields: Record<string, string> = {},
  ) {
    super(message);
    this.name = 'ApiError';
    this.code = code;
    this.status = status;
    this.fields = fields;
  }
}

// The API is same-origin in every supported deployment. Vite proxies /api to
// the Go server during development, and production serves both behind one
// origin. That keeps the session cookie first-party.
const API_BASE = import.meta.env.VITE_API_URL;

async function request<T>(path: string, init: RequestInit = {}): Promise<T> {
  const headers = new Headers(init.headers);
  if (init.body !== undefined) {
    headers.set('Content-Type', 'application/json');
  }

  let response: Response;
  try {
    response = await fetch(`${API_BASE}${path}`, {
      ...init,
      headers,
      credentials: 'same-origin',
    });
  } catch {
    throw new ApiError(
      'network_error',
      0,
      'Could not reach the server. Check your connection and try again.',
    );
  }

  const payload = (await response.json().catch(() => null)) as Envelope<T> | null;

  if (!response.ok || payload === null || payload.success !== true) {
    const failure = payload as FailureEnvelope | null;
    const rawCode = failure?.code;
    const code = rawCode && isApiCode(rawCode) ? rawCode : 'internal_error';

    throw new ApiError(
      code,
      response.status,
      failure?.error ?? 'Something went wrong. Please try again.',
      failure?.fields ?? {},
    );
  }

  return payload.data;
}

export async function getSession(): Promise<User | null> {
  try {
    const data = await request<SessionPayload>('/api/auth/session');

    return data.user;
  } catch (error) {
    if (error instanceof ApiError && error.code === 'unauthorized') {
      return null;
    }

    throw error;
  }
}

export async function getProviders(): Promise<Providers> {
  return request<Providers>('/api/auth/providers');
}

export async function signUp(input: SignUpInput): Promise<User> {
  const data = await request<SessionPayload>('/api/auth/signup', {
    method: 'POST',
    body: JSON.stringify(input),
  });

  return data.user;
}

export async function signIn(input: SignInInput): Promise<User> {
  const data = await request<SessionPayload>('/api/auth/login', {
    method: 'POST',
    body: JSON.stringify(input),
  });

  return data.user;
}

export async function signOut(): Promise<void> {
  await request<undefined>('/api/auth/logout', { method: 'POST' });
}

export function oauthStartUrl(provider: OAuthProvider): string {
  return `/api/auth/oauth/${provider}/start`;
}
