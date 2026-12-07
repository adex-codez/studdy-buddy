import { Button } from '~/components/ui/button';

export function EmptyLessons(props: { onCreate: () => void }) {
  return (
    <section class="relative overflow-hidden rounded-3xl border border-hairline bg-panel">
      <div class="pointer-events-none absolute inset-0 opacity-60 [background-image:radial-gradient(var(--page-dot)_1px,transparent_1px)] [background-size:20px_20px]" />
      <div class="relative grid gap-10 p-8 md:grid-cols-[1.05fr_1fr] md:items-center md:p-12 lg:p-14">
        <div class="flex flex-col items-start">
          <h2 class="max-w-md text-[2rem] leading-[1.05] font-semibold tracking-[-0.04em] text-ink sm:text-[2.4rem]">
            Nothing on the shelf yet.
          </h2>
          <p class="mt-4 max-w-sm text-sm leading-relaxed text-ink-soft">
            Lessons you create will appear here, with how often you study them
            and how far you have come.
          </p>
          <Button
            class="mt-7 gap-2"
            onClick={() => props.onCreate()}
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
            Create your first lesson
          </Button>
        </div>

        <div class="relative flex justify-center md:justify-end">
          <div class="pointer-events-none absolute inset-0 -z-0 rounded-full bg-accent-growth/8 blur-3xl" />
          <ShelfIllustration />
        </div>
      </div>
    </section>
  );
}

function ShelfIllustration() {
  return (
    <svg
      aria-hidden="true"
      class="relative w-full max-w-[380px]"
      viewBox="0 0 360 280"
    >
      <ellipse
        cx="180"
        cy="244"
        fill="var(--hairline)"
        opacity="0.7"
        rx="112"
        ry="12"
      />

      <g transform="rotate(-8 172 158)">
        <rect
          fill="var(--panel)"
          height="150"
          rx="14"
          stroke="var(--hairline)"
          stroke-width="1.5"
          width="176"
          x="84"
          y="86"
        />
        <rect fill="var(--accent-clay)" height="9" rx="4.5" width="42" x="102" y="102" opacity="0.7" />
      </g>

      <g transform="rotate(5 184 152)">
        <rect
          fill="var(--panel)"
          height="150"
          rx="14"
          stroke="var(--hairline)"
          stroke-width="1.5"
          width="176"
          x="96"
          y="72"
        />
        <rect fill="var(--accent-cobalt)" height="9" rx="4.5" width="42" x="114" y="88" opacity="0.7" />
      </g>

      <g transform="rotate(-1.5 180 148)">
        <rect
          fill="var(--panel)"
          height="158"
          rx="16"
          stroke="var(--hairline)"
          stroke-width="1.5"
          width="184"
          x="88"
          y="58"
        />
        <rect fill="var(--accent-growth)" height="10" rx="5" width="54" x="88" y="58" />

        <rect fill="var(--hairline)" height="6" rx="3" width="96" x="110" y="96" />
        <rect fill="var(--hairline)" height="6" rx="3" width="128" x="110" y="112" />
        <rect fill="var(--hairline)" height="6" rx="3" width="72" x="110" y="128" />

        <rect
          fill="none"
          height="42"
          rx="11"
          stroke="var(--hairline)"
          stroke-dasharray="5 6"
          width="146"
          x="110"
          y="158"
        />
        <rect fill="var(--accent-growth)" height="12" rx="1" width="2" x="124" y="172" class="shelf-caret" />
        <text
          fill="var(--ink-soft)"
          font-family="inherit"
          font-size="11"
          opacity="0.4"
          x="133"
          y="182"
        >
          Your first lesson
        </text>
        <path
          d="M233 173h12M239 167v12"
          stroke="var(--accent-growth)"
          stroke-linecap="round"
          stroke-width="2"
        />

        <path
          d="M240 58V45"
          stroke="var(--accent-growth)"
          stroke-linecap="round"
          stroke-width="2"
        />
        <path
          d="M240 47c0-6-5-11-11-11 0 6 5 11 11 11Z"
          fill="var(--accent-growth)"
          opacity="0.55"
        />
        <path
          d="M240 44c0-6 5-11 11-11 0 6-5 11-11 11Z"
          fill="var(--accent-growth)"
        />
      </g>
    </svg>
  );
}
