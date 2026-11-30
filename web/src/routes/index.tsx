import { For, createSignal } from 'solid-js';

import { Button } from '~/components/ui/button';
import {
  Card,
  CardContent,
  CardDescription,
  CardFooter,
  CardHeader,
  CardTitle,
} from '~/components/ui/card';

const stack = ['Solid 2', 'Vite start mode', 'Tailwind CSS 4', 'solid-ui'];

export default function Home() {
  const [clicks, setClicks] = createSignal(0);

  return (
    <main class="flex min-h-screen items-center justify-center p-6">
      <Card class="w-full max-w-md">
        <CardHeader>
          <CardTitle>Studdy Buddy</CardTitle>
          <CardDescription>
            The web app is wired. Start in <code>src/routes/index.tsx</code>.
          </CardDescription>
        </CardHeader>
        <CardContent class="flex flex-col gap-4">
          <ul class="flex flex-wrap gap-2">
            <For each={stack}>
              {(item) => (
                <li class="rounded-full border px-3 py-1 text-xs text-muted-foreground">
                  {item}
                </li>
              )}
            </For>
          </ul>
          <div class="flex items-center gap-3">
            <Button onClick={() => setClicks((count) => count + 1)}>
              Clicks: {clicks()}
            </Button>
            <span class="text-sm text-muted-foreground">Hydration works.</span>
          </div>
        </CardContent>
        <CardFooter class="text-xs text-muted-foreground">
          Server-rendered by SolidStart, styled with Tailwind and solid-ui.
        </CardFooter>
      </Card>
    </main>
  );
}
