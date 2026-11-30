const messages: Record<string, string> = {
  access_denied: 'Sign-in was cancelled.',
  account_conflict:
    'That email is already registered with a different sign-in method.',
  account_exists:
    'That email is already registered with a different sign-in method.',
  email_taken: 'An account with that email already exists. Sign in instead.',
  forbidden: 'The request was blocked. Reload the page and try again.',
  internal_error: 'Something went wrong on our side. Please try again.',
  invalid_credentials: 'That email and password combination is incorrect.',
  invalid_state: 'That sign-in link expired. Please try again.',
  network_error:
    'Could not reach the server. Check your connection and try again.',
  oauth_failed: 'Social sign-in failed. Please try again.',
  provider_unavailable: 'That sign-in provider is not configured yet.',
  unauthorized: 'Your session has expired. Sign in again.',
  validation_failed: 'Check the highlighted fields and try again.',
};

export function authErrorMessage(code: string): string {
  return messages[code] ?? 'Something went wrong. Please try again.';
}
