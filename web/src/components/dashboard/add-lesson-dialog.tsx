import { For, createSignal, onSettled } from 'solid-js';

import { Button } from '~/components/ui/button';
import { Input } from '~/components/ui/input';
import {
  frequencyLabels,
  lessonFrequencies,
  type LessonFrequency,
} from '~/lib/lessons';
import { cn } from '~/lib/utils';

export type NewLessonInput = {
  name: string;
  frequency: LessonFrequency;
  totalSessions: number;
};

export function AddLessonDialog(props: {
  onClose: () => void;
  onCreate: (input: NewLessonInput) => void;
}) {
  const [name, setName] = createSignal('');
  const [frequency, setFrequency] = createSignal<LessonFrequency>('weekly');
  const [totalSessions, setTotalSessions] = createSignal('12');
  const [error, setError] = createSignal('');

  let dialog: HTMLDivElement | undefined;

  onSettled(() => {
    dialog?.querySelector<HTMLInputElement>('#lesson-name')?.focus();

    function handleKeyDown(event: KeyboardEvent) {
      if (event.key === 'Escape') {
        event.preventDefault();
        props.onClose();

        return;
      }

      if (event.key !== 'Tab') {
        return;
      }

      const focusable = dialog?.querySelectorAll<HTMLElement>(
        'button:not([disabled]), input:not([disabled]), a[href]',
      );

      if (focusable === undefined || focusable.length === 0) {
        return;
      }

      const first = focusable[0];
      const last = focusable[focusable.length - 1];

      if (event.shiftKey && document.activeElement === first) {
        event.preventDefault();
        last.focus();
      } else if (!event.shiftKey && document.activeElement === last) {
        event.preventDefault();
        first.focus();
      }
    }

    document.addEventListener('keydown', handleKeyDown);

    return () => {
      document.removeEventListener('keydown', handleKeyDown);
    };
  });

  function submit(event: SubmitEvent) {
    event.preventDefault();

    const value = name().trim();
    const sessions = Number(totalSessions());

    if (value.length === 0) {
      setError('Give your lesson a name.');

      return;
    }

    if (!Number.isFinite(sessions) || sessions < 1 || sessions > 500) {
      setError('Choose between 1 and 500 sessions.');

      return;
    }

    props.onCreate({
      name: value,
      frequency: frequency(),
      totalSessions: Math.round(sessions),
    });
  }

  return (
    <div class="fixed inset-0 z-50 flex items-end justify-center p-4 sm:items-center">
      <button
        aria-hidden="true"
        class="absolute inset-0 cursor-default bg-ink/30 backdrop-blur-[2px]"
        onClick={() => props.onClose()}
        tabindex="-1"
        type="button"
      />

      <div
        ref={(element) => {
          dialog = element;
        }}
        aria-labelledby="add-lesson-title"
        aria-modal="true"
        class="relative w-full max-w-md rounded-2xl border border-hairline bg-panel p-6 shadow-2xl shadow-ink/20"
        role="dialog"
      >
        <div class="flex items-start justify-between gap-4">
          <div>
            <h2
              class="text-lg font-semibold tracking-[-0.02em] text-ink"
              id="add-lesson-title"
            >
              New lesson
            </h2>
            <p class="mt-1 text-sm text-ink-soft">
              Add something you want to study on a regular rhythm.
            </p>
          </div>
          <button
            aria-label="Close"
            class="grid size-8 shrink-0 place-items-center rounded-lg text-ink-soft outline-none transition-colors hover:bg-ink/5 hover:text-ink focus-visible:ring-3 focus-visible:ring-ring/40"
            onClick={() => props.onClose()}
            type="button"
          >
            <svg aria-hidden="true" class="size-4" fill="none" viewBox="0 0 16 16">
              <path
                d="m4.5 4.5 7 7m0-7-7 7"
                stroke="currentColor"
                stroke-linecap="round"
                stroke-width="1.5"
              />
            </svg>
          </button>
        </div>

        <form class="mt-6 flex flex-col gap-5" novalidate onSubmit={submit}>
          <div class="flex flex-col gap-1.5">
            <label class="text-sm font-medium text-ink" for="lesson-name">
              Lesson name
            </label>
            <Input
              aria-invalid={error() ? 'true' : undefined}
              id="lesson-name"
              maxlength="60"
              onInput={(event) => {
                setName(event.currentTarget.value);
                setError('');
              }}
              placeholder="e.g. Spanish Vocabulary"
              value={name()}
            />
          </div>

          <fieldset class="flex flex-col gap-2">
            <legend class="mb-1.5 text-sm font-medium text-ink">
              How often?
            </legend>
            <div class="grid grid-cols-2 gap-2">
              <For each={lessonFrequencies}>
                {(option) => (
                  <button
                    aria-pressed={
                      frequency() === option ? 'true' : 'false'
                    }
                    class={cn(
                      'h-9 rounded-lg border px-3 text-sm font-medium outline-none transition-colors focus-visible:ring-3 focus-visible:ring-ring/40',
                      frequency() === option
                        ? 'border-ink bg-ink text-page'
                        : 'border-hairline bg-panel text-ink-soft hover:border-ink/25 hover:text-ink',
                    )}
                    onClick={() => setFrequency(option)}
                    type="button"
                  >
                    {frequencyLabels[option]}
                  </button>
                )}
              </For>
            </div>
          </fieldset>

          <div class="flex flex-col gap-1.5">
            <label class="text-sm font-medium text-ink" for="lesson-sessions">
              Total sessions
            </label>
            <Input
              id="lesson-sessions"
              inputmode="numeric"
              max="500"
              min="1"
              onInput={(event) => {
                setTotalSessions(event.currentTarget.value);
                setError('');
              }}
              type="number"
              value={totalSessions()}
            />
          </div>

          {error() ? (
            <p class="text-sm text-destructive" role="alert">
              {error()}
            </p>
          ) : null}

          <div class="mt-1 flex items-center justify-end gap-2">
            <Button
              onClick={() => props.onClose()}
              size="lg"
              type="button"
              variant="ghost"
            >
              Cancel
            </Button>
            <Button size="lg" type="submit">
              Add lesson
            </Button>
          </div>
        </form>
      </div>
    </div>
  );
}
