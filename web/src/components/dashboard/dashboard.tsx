import { For, Show, createMemo, createSignal } from 'solid-js';

import { Button } from '~/components/ui/button';
import type { User } from '~/lib/api';
import {
  averageProgress,
  demoLessons,
  lessonAccentOrder,
  type Lesson,
} from '~/lib/lessons';
import { cn } from '~/lib/utils';

import { AddLessonDialog, type NewLessonInput } from './add-lesson-dialog';
import { DashboardHeader } from './dashboard-header';
import { EmptyLessons } from './empty-lessons';
import { LessonCard } from './lesson-card';

type Preview = 'lessons' | 'empty';

let lessonSequence = 0;

export function Dashboard(props: {
  user: User;
  onSignOut: () => Promise<void>;
}) {
  const [lessons, setLessons] = createSignal<Lesson[]>(demoLessons);
  const [preview, setPreview] = createSignal<Preview>('lessons');
  const [dialogOpen, setDialogOpen] = createSignal(false);

  const visibleLessons = () =>
    preview() === 'empty' ? ([] as Lesson[]) : lessons();

  const summary = createMemo(() => {
    if (preview() === 'empty') {
      return 'Previewing the empty shelf.';
    }

    const list = lessons();
    const count = list.length;

    if (count === 0) {
      return 'No lessons yet. Create one to get started.';
    }

    return `${count} ${count === 1 ? 'lesson' : 'lessons'}, averaging ${averageProgress(list)}% progress.`;
  });

  function addLesson(input: NewLessonInput) {
    const accent = lessonAccentOrder[lessonSequence % lessonAccentOrder.length];
    lessonSequence += 1;

    const lesson: Lesson = {
      id: `lesson-${Date.now()}`,
      name: input.name,
      frequency: input.frequency,
      completedSessions: 0,
      totalSessions: input.totalSessions,
      accent,
    };

    setLessons((current) => [lesson, ...current]);
    setPreview('lessons');
    setDialogOpen(false);
  }

  return (
    <div class="dashboard-canvas min-h-screen text-ink">
      <DashboardHeader onSignOut={props.onSignOut} user={props.user} />

      <main class="mx-auto w-full max-w-7xl px-5 pt-10 pb-24 sm:px-8 sm:pt-14">
        <div class="flex flex-col gap-6 border-b border-hairline pb-6 sm:flex-row sm:items-end sm:justify-between">
          <div class="flex flex-col gap-2">
            <h1 class="text-[2.15rem] leading-[1.05] font-semibold tracking-[-0.045em] text-ink sm:text-[2.6rem]">
              Your lessons
            </h1>
            <p class="text-sm text-ink-soft">{summary()}</p>
          </div>

          <div class="flex flex-wrap items-center gap-3">
            <PreviewToggle onChange={setPreview} value={preview()} />
            <Button
              class="gap-1.5"
              onClick={() => setDialogOpen(true)}
              size="lg"
            >
              <svg aria-hidden="true" class="size-4" fill="none" viewBox="0 0 16 16">
                <path
                  d="M8 3.5v9M3.5 8h9"
                  stroke="currentColor"
                  stroke-linecap="round"
                  stroke-width="1.6"
                />
              </svg>
              New lesson
            </Button>
          </div>
        </div>

        <div class="pt-6">
          <Show
            fallback={<EmptyLessons onCreate={() => setDialogOpen(true)} />}
            when={visibleLessons().length > 0}
          >
            <div class="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-3">
              <For each={visibleLessons()}>
                {(lesson) => <LessonCard lesson={lesson} />}
              </For>
            </div>
          </Show>
        </div>
      </main>

      <Show when={dialogOpen()}>
        <AddLessonDialog
          onClose={() => setDialogOpen(false)}
          onCreate={addLesson}
        />
      </Show>
    </div>
  );
}

function PreviewToggle(props: {
  value: Preview;
  onChange: (value: Preview) => void;
}) {
  return (
    <div class="flex items-center gap-2">
      <span class="text-xs font-medium text-ink-soft">Preview</span>
      <div
        aria-label="Lesson preview"
        class="inline-flex items-center gap-0.5 rounded-full border border-hairline bg-panel p-0.5"
        role="group"
      >
        <PreviewButton
          active={props.value === 'lessons'}
          label="Lessons"
          onClick={() => props.onChange('lessons')}
        />
        <PreviewButton
          active={props.value === 'empty'}
          label="Empty"
          onClick={() => props.onChange('empty')}
        />
      </div>
    </div>
  );
}

function PreviewButton(props: {
  active: boolean;
  label: string;
  onClick: () => void;
}) {
  return (
    <button
      aria-pressed={props.active ? 'true' : 'false'}
      class={cn(
        'h-7 rounded-full px-3 text-xs font-medium outline-none transition-colors focus-visible:ring-3 focus-visible:ring-ring/40',
        props.active
          ? 'bg-ink text-page'
          : 'text-ink-soft hover:text-ink',
      )}
      onClick={() => props.onClick()}
      type="button"
    >
      {props.label}
    </button>
  );
}
