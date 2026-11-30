import { Show, createSignal } from 'solid-js';

import { Button } from '~/components/ui/button';
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '~/components/ui/card';
import { useAuth } from '~/lib/auth';

export default function Home() {
  const auth = useAuth();
  const [signOutError, setSignOutError] = createSignal('');
  const [signingOut, setSigningOut] = createSignal(false);

  async function handleSignOut() {
    setSignOutError('');
    setSigningOut(true);
    try {
      await auth.signOut();
    } catch {
      setSignOutError('Could not sign out. Please try again.');
    } finally {
      setSigningOut(false);
    }
  }

  return (
    <main class="flex min-h-screen items-center justify-center p-6">
      <div class="w-full max-w-md">
        <Show fallback={<LoadingCard />} when={auth.user() !== undefined}>
          <Show fallback={<SignedOutCard />} when={auth.user()}>
            {(user) => (
              <Card>
                <CardHeader>
                  <CardTitle>
                    Welcome, {user().displayName || user().email}
                  </CardTitle>
                  <CardDescription>
                    Your Studdy Buddy account is ready.
                  </CardDescription>
                </CardHeader>
                <CardContent class="flex flex-col gap-4">
                  <div class="rounded-lg border bg-muted/40 px-3 py-2 text-sm">
                    <p class="font-medium break-all">{user().email}</p>
                    <p class="text-muted-foreground">
                      {user().hasPassword
                        ? 'Email and password sign-in'
                        : 'Social sign-in'}
                    </p>
                  </div>

                  <Show when={signOutError()}>
                    {(message) => (
                      <p
                        class="rounded-lg border border-destructive/30 bg-destructive/10 px-3 py-2 text-sm text-destructive"
                        role="alert"
                      >
                        {message()}
                      </p>
                    )}
                  </Show>

                  <Button
                    disabled={signingOut()}
                    onClick={() => void handleSignOut()}
                    size="lg"
                    variant="outline"
                  >
                    {signingOut() ? 'Signing out…' : 'Sign out'}
                  </Button>
                </CardContent>
              </Card>
            )}
          </Show>
        </Show>
      </div>
    </main>
  );
}

function LoadingCard() {
  return (
    <Card>
      <CardHeader>
        <CardTitle>Studdy Buddy</CardTitle>
        <CardDescription>Checking your session…</CardDescription>
      </CardHeader>
    </Card>
  );
}

function SignedOutCard() {
  return (
    <Card>
      <CardHeader>
        <CardTitle>Studdy Buddy</CardTitle>
        <CardDescription>
          Sign in or create an account to start studying.
        </CardDescription>
      </CardHeader>
      <CardContent class="flex flex-col gap-2">
        <Button as="a" href="/signup" size="lg">
          Create an account
        </Button>
        <Button as="a" href="/login" size="lg" variant="outline">
          Sign in
        </Button>
      </CardContent>
    </Card>
  );
}
