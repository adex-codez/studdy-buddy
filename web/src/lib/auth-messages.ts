import { isApiCode, type ApiCode } from './api-codes';

const CODE_MESSAGES = {
  account_conflict:
    'That email is already registered with a different sign-in method.',
  book_not_found: 'That book could not be found.',
  book_too_large: 'That file is too large. Upload a book under 50 MB.',
  book_unreadable: 'That book could not be read. Try another copy of the file.',
  email_taken: 'An account with that email already exists. Sign in instead.',
  forbidden: 'The request was blocked. Reload the page and try again.',
  internal_error: 'Something went wrong on our side. Please try again.',
  invalid_credentials: 'That email and password combination is incorrect.',
  oauth_failed: 'Social sign-in failed. Please try again.',
  provider_unavailable: 'That sign-in provider is not configured yet.',
  service_unavailable: 'Something went wrong. Please try again.',
  unauthorized: 'Your session has expired. Sign in again.',
  unsupported_book_format: 'Upload a PDF or EPUB file.',
  validation_failed: 'Check the highlighted fields and try again.',
} satisfies Record<ApiCode, string>;

const CLIENT_CODES = [
  'access_denied',
  'account_exists',
  'invalid_state',
  'network_error',
] as const;

type ClientCode = (typeof CLIENT_CODES)[number];

const CLIENT_CODE_MESSAGES = {
  access_denied: 'Sign-in was cancelled.',
  account_exists:
    'That email is already registered with a different sign-in method.',
  invalid_state: 'That sign-in link expired. Please try again.',
  network_error:
    'Could not reach the server. Check your connection and try again.',
} satisfies Record<ClientCode, string>;

function isClientCode(value: string): value is ClientCode {
  return (CLIENT_CODES as readonly string[]).includes(value);
}

export function authErrorMessage(code: string): string {
  if (isApiCode(code)) {
    return CODE_MESSAGES[code];
  }
  if (isClientCode(code)) {
    return CLIENT_CODE_MESSAGES[code];
  }
  return 'Something went wrong. Please try again.';
}
