import type { RouteDefinition } from '@solidjs/router';
import { httpStatus } from '@solidjs/web';

import { Button } from '~/components/ui/button';

export const route = {
  preload: () => httpStatus(404),
} satisfies RouteDefinition;

export default function NotFound() {
  return (
    <main class="flex min-h-screen flex-col items-center justify-center gap-4 p-6 text-center">
      <p class="text-sm font-medium text-muted-foreground">404</p>
      <h1 class="text-2xl font-semibold">Page not found</h1>
      <p class="max-w-sm text-sm text-muted-foreground">
        The page you asked for does not exist.
      </p>
      <Button as="a" href="/" variant="outline">
        Back home
      </Button>
    </main>
  );
}
