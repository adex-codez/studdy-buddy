import { useLocation, useNavigate } from '@solidjs/router';
import {
  Show,
  createEffect,
  createMemo,
  createSignal,
} from 'solid-js';
import {
  email as emailAction,
  maxLength,
  minLength,
  nonEmpty,
  object,
  pipe,
  safeParse,
  string,
  trim,
} from 'valibot';

import { ProviderIcon } from '~/components/auth/provider-icon';
import { Button } from '~/components/ui/button';
import {
  Card,
  CardContent,
  CardDescription,
  CardFooter,
  CardHeader,
  CardTitle,
} from '~/components/ui/card';
import { Input } from '~/components/ui/input';
import { ApiError, oauthStartUrl, type OAuthProvider } from '~/lib/api';
import { useAuth } from '~/lib/auth';
import { authErrorMessage } from '~/lib/auth-messages';
import { cn } from '~/lib/utils';

const emailSchema = pipe(
  string(),
  trim(),
  nonEmpty('Enter your email address.'),
  emailAction('Enter a valid email address.'),
  maxLength(254, 'Email is too long.'),
);

const signUpSchema = object({
  email: emailSchema,
  password: pipe(
    string(),
    nonEmpty('Choose a password.'),
    minLength(8, 'Use at least 8 characters.'),
    maxLength(128, 'Use at most 128 characters.'),
  ),
  displayName: pipe(
    string(),
    trim(),
    maxLength(100, 'Use at most 100 characters.'),
  ),
});

const signInSchema = object({
  email: emailSchema,
  password: pipe(string(), nonEmpty('Enter your password.')),
});

type AuthFormProps = {
  mode: 'signup' | 'login';
};

type Issue = {
  message: string;
  path?: readonly { key: unknown }[];
};

export function AuthForm(props: AuthFormProps) {
  const auth = useAuth();
  const navigate = useNavigate();
  const location = useLocation();

  const [email, setEmail] = createSignal('');
  const [password, setPassword] = createSignal('');
  const [displayName, setDisplayName] = createSignal('');
  const [fieldErrors, setFieldErrors] = createSignal<Record<string, string>>({});
  const [formError, setFormError] = createSignal('');
  const [submitting, setSubmitting] = createSignal(false);

  const isSignUp = () => props.mode === 'signup';
  const bothProviders = () => auth.providers().google && auth.providers().apple;

  const oauthError = createMemo(() => {
    const value = location.query.error;

    return typeof value === 'string' ? authErrorMessage(value) : '';
  });

  createEffect(
    () => auth.user(),
    (current) => {
      if (current) {
        navigate('/', { replace: true, scroll: false });
      }
    },
  );

  function clearFieldError(field: string) {
    setFieldErrors((errors) => {
      if (errors[field] === undefined) {
        return errors;
      }

      const next = { ...errors };
      delete next[field];

      return next;
    });
  }

  function applyIssues(issues: readonly Issue[]) {
    const next: Record<string, string> = {};

    for (const issue of issues) {
      const key = issue.path?.[0]?.key;
      if (typeof key === 'string' && next[key] === undefined) {
        next[key] = issue.message;
      }
    }

    setFieldErrors(next);
  }

  function handleFailure(error: unknown) {
    if (error instanceof ApiError) {
      if (error.code === 'validation_failed') {
        setFieldErrors(error.fields);
        setFormError(authErrorMessage(error.code));

        return;
      }

      setFormError(authErrorMessage(error.code));

      return;
    }

    setFormError('Something went wrong. Please try again.');
  }

  async function submit(event: SubmitEvent) {
    event.preventDefault();

    if (submitting()) {
      return;
    }

    setFormError('');

    if (isSignUp()) {
      const result = safeParse(signUpSchema, {
        email: email(),
        password: password(),
        displayName: displayName(),
      });

      if (!result.success) {
        applyIssues(result.issues);

        return;
      }

      setFieldErrors({});
      setSubmitting(true);
      try {
        await auth.signUp(result.output);
        navigate('/', { replace: true, scroll: false });
      } catch (error) {
        handleFailure(error);
      } finally {
        setSubmitting(false);
      }

      return;
    }

    const result = safeParse(signInSchema, {
      email: email(),
      password: password(),
    });

    if (!result.success) {
      applyIssues(result.issues);

      return;
    }

    setFieldErrors({});
    setSubmitting(true);
    try {
      await auth.signIn(result.output);
      navigate('/', { replace: true, scroll: false });
    } catch (error) {
      handleFailure(error);
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <main class="flex min-h-screen items-center justify-center p-6">
      <div class="w-full max-w-sm">
        <Card>
          <CardHeader>
            <CardTitle>
              {isSignUp() ? 'Create your account' : 'Welcome back'}
            </CardTitle>
            <CardDescription>
              {isSignUp()
                ? 'Start studying smarter with Studdy Buddy.'
                : 'Sign in to pick up where you left off.'}
            </CardDescription>
          </CardHeader>

          <CardContent class="flex flex-col gap-5">
            <Show when={oauthError()}>
              {(message) => (
                <p
                  class="rounded-lg border border-destructive/30 bg-destructive/10 px-3 py-2 text-sm text-destructive"
                  role="alert"
                >
                  {message()}
                </p>
              )}
            </Show>

            <Show when={formError()}>
              {(message) => (
                <p
                  class="rounded-lg border border-destructive/30 bg-destructive/10 px-3 py-2 text-sm text-destructive"
                  role="alert"
                >
                  {message()}
                </p>
              )}
            </Show>

            <form class="flex flex-col gap-4" novalidate onSubmit={submit}>
              <Field
                autocomplete="email"
                error={fieldErrors().email}
                id="email"
                label="Email"
                onInput={(value) => {
                  setEmail(value);
                  clearFieldError('email');
                }}
                type="email"
                value={email()}
              />

              <Show when={isSignUp()}>
                <Field
                  autocomplete="name"
                  error={fieldErrors().displayName}
                  id="display-name"
                  label="Display name"
                  onInput={(value) => {
                    setDisplayName(value);
                    clearFieldError('displayName');
                  }}
                  value={displayName()}
                />
              </Show>

              <Field
                autocomplete={isSignUp() ? 'new-password' : 'current-password'}
                error={fieldErrors().password}
                id="password"
                label="Password"
                onInput={(value) => {
                  setPassword(value);
                  clearFieldError('password');
                }}
                type="password"
                value={password()}
              />

              <Button
                class="mt-1 w-full"
                disabled={submitting()}
                size="lg"
                type="submit"
              >
                {submitting()
                  ? isSignUp()
                    ? 'Creating account…'
                    : 'Signing in…'
                  : isSignUp()
                    ? 'Create account'
                    : 'Sign in'}
              </Button>
            </form>

            <Show when={auth.providers().google || auth.providers().apple}>
              <div class="flex items-center gap-3">
                <span class="h-px flex-1 bg-border" />
                <span class="text-[0.7rem] font-medium tracking-wide text-muted-foreground uppercase">
                  or continue with
                </span>
                <span class="h-px flex-1 bg-border" />
              </div>

              <div
                class={cn(
                  'grid gap-2',
                  bothProviders() && 'sm:grid-cols-2',
                )}
              >
                <Show when={auth.providers().google}>
                  <ProviderButton provider="google" />
                </Show>
                <Show when={auth.providers().apple}>
                  <ProviderButton provider="apple" />
                </Show>
              </div>
            </Show>
          </CardContent>

          <CardFooter class="justify-center text-sm text-muted-foreground">
            <Show
              fallback={
                <p>
                  New here?{' '}
                  <a
                    class="font-medium text-foreground underline-offset-4 hover:underline"
                    href="/signup"
                  >
                    Create an account
                  </a>
                </p>
              }
              when={isSignUp()}
            >
              <p>
                Already have an account?{' '}
                <a
                  class="font-medium text-foreground underline-offset-4 hover:underline"
                  href="/login"
                >
                  Sign in
                </a>
              </p>
            </Show>
          </CardFooter>
        </Card>
      </div>
    </main>
  );
}

type FieldProps = {
  id: string;
  label: string;
  value: string;
  error?: string;
  type?: string;
  autocomplete?: string;
  onInput: (value: string) => void;
};

function Field(props: FieldProps) {
  return (
    <div class="flex flex-col gap-1.5">
      <label class="text-sm font-medium" for={props.id}>
        {props.label}
      </label>
      <Input
        aria-describedby={props.error ? `${props.id}-error` : undefined}
        aria-invalid={props.error ? 'true' : undefined}
        autocomplete={props.autocomplete}
        id={props.id}
        name={props.id}
        onInput={(event) => props.onInput(event.currentTarget.value)}
        type={props.type ?? 'text'}
        value={props.value}
      />
      <Show when={props.error}>
        {(message) => (
          <p class="text-sm text-destructive" id={`${props.id}-error`}>
            {message()}
          </p>
        )}
      </Show>
    </div>
  );
}

function ProviderButton(props: { provider: OAuthProvider }) {
  return (
    <Button
      as="a"
      class="w-full gap-2"
      href={oauthStartUrl(props.provider)}
      size="lg"
      variant="outline"
    >
      <ProviderIcon class="size-4" provider={props.provider} />
      {props.provider === 'google' ? 'Google' : 'Apple'}
    </Button>
  );
}
