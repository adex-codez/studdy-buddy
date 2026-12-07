import { For, Show } from 'solid-js';

import { BrandLockup, BrandMark } from '~/components/dashboard/brand';
import { Dashboard } from '~/components/dashboard/dashboard';
import { Button } from '~/components/ui/button';
import { useAuth } from '~/lib/auth';

const skeletonCards = [0, 1, 2, 3, 4, 5];

export default function Home() {
  const auth = useAuth();

  return (
    <Show fallback={<DashboardSkeleton />} when={auth.user() !== undefined}>
      <Show fallback={<SignedOut />} when={auth.user()}>
        {(user) => <Dashboard onSignOut={auth.signOut} user={user()} />}
      </Show>
    </Show>
  );
}

function SignedOut() {
  return (
    <div class="dashboard-canvas flex min-h-screen flex-col">
      <header class="mx-auto flex h-16 w-full max-w-7xl items-center px-5 sm:px-8">
        <BrandLockup />
      </header>

      <main class="grid flex-1 place-items-center px-5 py-12">
        <div class="w-full max-w-md rounded-3xl border border-hairline bg-panel p-8 text-center">
          <BrandMark class="mx-auto size-12 rounded-2xl" />
          <h1 class="mt-5 text-2xl font-semibold tracking-[-0.03em] text-ink">
            Study, one lesson at a time.
          </h1>
          <p class="mx-auto mt-2 max-w-xs text-sm leading-relaxed text-ink-soft">
            Sign in or create an account to see your lesson shelf.
          </p>
          <div class="mt-6 grid gap-2">
            <Button as="a" href="/signup" size="lg">
              Create an account
            </Button>
            <Button as="a" href="/login" size="lg" variant="outline">
              Sign in
            </Button>
          </div>
        </div>
      </main>
    </div>
  );
}

function DashboardSkeleton() {
  return (
    <div class="dashboard-canvas min-h-screen">
      <header class="border-b border-hairline/80">
        <div class="mx-auto flex h-16 w-full max-w-7xl items-center justify-between px-5 sm:px-8">
          <div class="flex items-center gap-2.5">
            <div class="size-8 animate-pulse rounded-[10px] bg-ink/10 motion-reduce:animate-none" />
            <div class="h-3.5 w-28 animate-pulse rounded-full bg-ink/10 motion-reduce:animate-none" />
          </div>
          <div class="h-9 w-36 animate-pulse rounded-full bg-ink/10 motion-reduce:animate-none" />
        </div>
      </header>

      <main class="mx-auto w-full max-w-7xl px-5 pt-10 pb-24 sm:px-8 sm:pt-14">
        <div class="flex flex-col gap-2 border-b border-hairline pb-6">
          <div class="h-9 w-56 animate-pulse rounded-lg bg-ink/10 motion-reduce:animate-none" />
          <div class="h-3.5 w-64 animate-pulse rounded-full bg-ink/10 motion-reduce:animate-none" />
        </div>

        <div class="grid grid-cols-1 gap-4 pt-6 sm:grid-cols-2 xl:grid-cols-3">
          <For each={skeletonCards}>
            {() => (
              <div class="h-[164px] animate-pulse rounded-2xl border border-hairline bg-panel motion-reduce:animate-none" />
            )}
          </For>
        </div>
      </main>
    </div>
  );
}
