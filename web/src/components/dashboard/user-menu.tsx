import { Show, createSignal, onSettled } from 'solid-js';

import type { User } from '~/lib/api';
import { cn } from '~/lib/utils';

function initials(name: string, email: string) {
  const source = name.trim() || email;
  const parts = source.split(/\s+/).filter(Boolean);

  if (parts.length >= 2) {
    return `${parts[0][0]}${parts[parts.length - 1][0]}`.toUpperCase();
  }

  return source.slice(0, 2).toUpperCase();
}

export function UserMenu(props: {
  user: User;
  onSignOut: () => Promise<void>;
}) {
  const [open, setOpen] = createSignal(false);
  const [signingOut, setSigningOut] = createSignal(false);
  const [error, setError] = createSignal('');

  let trigger: HTMLButtonElement | undefined;
  let panel: HTMLDivElement | undefined;

  const monogram = () => initials(props.user.displayName, props.user.email);
  const label = () => props.user.displayName.trim() || props.user.email;

  function close(returnFocus: boolean) {
    setOpen(false);
    setError('');

    if (returnFocus) {
      trigger?.focus();
    }
  }

  onSettled(() => {
    function handlePointerDown(event: PointerEvent) {
      if (!open()) {
        return;
      }

      const target = event.target as Node | null;

      if (
        target !== null &&
        !panel?.contains(target) &&
        !trigger?.contains(target)
      ) {
        close(false);
      }
    }

    function handleKeyDown(event: KeyboardEvent) {
      if (event.key === 'Escape' && open()) {
        close(true);
      }
    }

    document.addEventListener('pointerdown', handlePointerDown);
    document.addEventListener('keydown', handleKeyDown);

    return () => {
      document.removeEventListener('pointerdown', handlePointerDown);
      document.removeEventListener('keydown', handleKeyDown);
    };
  });

  async function signOut() {
    setError('');
    setSigningOut(true);

    try {
      await props.onSignOut();
    } catch {
      setError('Could not log out. Please try again.');
    } finally {
      setSigningOut(false);
    }
  }

  return (
    <div class="relative">
      <button
        ref={(element) => {
          trigger = element;
        }}
        aria-controls="account-menu"
        aria-expanded={open() ? 'true' : 'false'}
        aria-haspopup="menu"
        aria-label={`Open account menu for ${label()}`}
        class="flex items-center gap-2 rounded-full border border-hairline bg-panel py-1 pr-2 pl-1 outline-none transition-colors hover:bg-ink/5 focus-visible:ring-3 focus-visible:ring-ring/40 sm:pl-3"
        onClick={() => {
          if (open()) {
            close(true);
          } else {
            setOpen(true);
          }
        }}
        type="button"
      >
        <span class="hidden max-w-44 truncate text-sm font-medium text-ink sm:block">
          {label()}
        </span>
        <span class="grid size-8 place-items-center rounded-full bg-ink text-[0.7rem] font-semibold tracking-wide text-page">
          {monogram()}
        </span>
        <svg
          aria-hidden="true"
          class={cn(
            'size-3.5 text-ink-soft transition-transform duration-200',
            open() && 'rotate-180',
          )}
          fill="none"
          viewBox="0 0 16 16"
        >
          <path
            d="m4 6 4 4 4-4"
            stroke="currentColor"
            stroke-linecap="round"
            stroke-linejoin="round"
            stroke-width="1.5"
          />
        </svg>
      </button>

      <Show when={open()}>
        <div
          ref={(element) => {
            panel = element;
            element.focus();
          }}
          aria-label="Account"
          class="absolute top-[calc(100%+0.5rem)] right-0 z-50 w-72 origin-top-right overflow-hidden rounded-2xl border border-hairline bg-panel p-1.5 shadow-xl shadow-ink/10 outline-none"
          id="account-menu"
          role="menu"
          tabindex="-1"
        >
          <div class="flex items-center gap-3 rounded-xl px-2.5 py-3">
            <span class="grid size-10 shrink-0 place-items-center rounded-full bg-ink text-xs font-semibold tracking-wide text-page">
              {monogram()}
            </span>
            <div class="min-w-0">
              <p class="truncate text-sm font-semibold text-ink">{label()}</p>
              <p class="truncate text-xs text-ink-soft">{props.user.email}</p>
            </div>
          </div>

          <div class="my-1 h-px bg-hairline" />

          <Show when={error()}>
            {(message) => (
              <p
                class="mx-1 mb-1 rounded-lg bg-destructive/10 px-2.5 py-2 text-xs text-destructive"
                role="alert"
              >
                {message()}
              </p>
            )}
          </Show>

          <button
            class="flex w-full items-center gap-2 rounded-xl px-2.5 py-2 text-left text-sm font-medium text-ink outline-none transition-colors hover:bg-ink/5 focus-visible:bg-ink/5 disabled:opacity-60"
            disabled={signingOut()}
            onClick={() => void signOut()}
            role="menuitem"
            type="button"
          >
            <svg
              aria-hidden="true"
              class="size-4 text-ink-soft"
              fill="none"
              viewBox="0 0 20 20"
            >
              <path
                d="M8 4H5.5A1.5 1.5 0 0 0 4 5.5v9A1.5 1.5 0 0 0 5.5 16H8M13 13l3-3-3-3M16 10H8"
                stroke="currentColor"
                stroke-linecap="round"
                stroke-linejoin="round"
                stroke-width="1.5"
              />
            </svg>
            {signingOut() ? 'Logging out…' : 'Log out'}
          </button>
        </div>
      </Show>
    </div>
  );
}
