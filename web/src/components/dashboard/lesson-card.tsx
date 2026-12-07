import { For } from 'solid-js';

import {
  frequencyLabels,
  lessonAccents,
  lessonProgress,
  type Lesson,
} from '~/lib/lessons';
import { cn } from '~/lib/utils';

const SEGMENTS = 10;
const segmentIndexes = Array.from({ length: SEGMENTS }, (_, index) => index);

export function LessonCard(props: { lesson: Lesson }) {
  const accent = () => lessonAccents[props.lesson.accent];
  const percent = () => lessonProgress(props.lesson);
  const filled = () => {
    if (percent() === 0) {
      return 0;
    }

    return Math.max(1, Math.round((percent() / 100) * SEGMENTS));
  };

  return (
    <article class="flex min-h-[164px] flex-col rounded-2xl border border-hairline bg-panel p-5">
      <div class="flex items-start justify-between gap-3">
        <div class="flex min-w-0 flex-col gap-2.5">
          <span
            aria-hidden="true"
            class={cn('h-1.5 w-9 rounded-full', accent())}
          />
          <h3 class="line-clamp-2 text-[1.05rem] leading-snug font-semibold tracking-[-0.015em] text-ink">
            {props.lesson.name}
          </h3>
        </div>

        <span class="inline-flex shrink-0 items-center gap-1.5 rounded-full border border-hairline bg-page px-2.5 py-1 text-[0.7rem] font-medium text-ink-soft">
          <svg aria-hidden="true" class="size-3" fill="none" viewBox="0 0 12 12">
            <path
              d="M2 3.5h6.5M2 3.5 3.5 2M2 3.5 3.5 5M10 8.5H3.5M10 8.5 8.5 7M10 8.5 8.5 10"
              stroke="currentColor"
              stroke-linecap="round"
              stroke-linejoin="round"
              stroke-width="1.1"
            />
          </svg>
          {frequencyLabels[props.lesson.frequency]}
        </span>
      </div>

      <div class="mt-auto flex flex-col gap-2.5 pt-6">
        <div class="flex items-baseline justify-between gap-3">
          <span class="text-xs text-ink-soft tabular-nums">
            {props.lesson.completedSessions} of {props.lesson.totalSessions}{' '}
            sessions
          </span>
          <span class="text-[0.95rem] font-semibold text-ink tabular-nums">
            {percent()}%
          </span>
        </div>

        <div
          aria-label={`${props.lesson.name} progress`}
          aria-valuemax={100}
          aria-valuemin={0}
          aria-valuenow={percent()}
          class="flex gap-[3px]"
          role="progressbar"
        >
          <For each={segmentIndexes}>
            {(index) => (
              <span
                aria-hidden="true"
                class={cn(
                  'h-1.5 flex-1 rounded-full',
                  index < filled() ? accent() : 'bg-hairline',
                )}
              />
            )}
          </For>
        </div>
      </div>
    </article>
  );
}
