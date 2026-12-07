import { cn } from '~/lib/utils';

export function BrandMark(props: { class?: string }) {
  return (
    <span
      aria-hidden="true"
      class={cn(
        'grid size-8 shrink-0 place-items-center rounded-[10px] bg-[#1d3148] text-[#8fd3b8]',
        props.class,
      )}
    >
      <svg class="size-[55%]" fill="none" viewBox="0 0 24 24">
        <path
          d="M12 20.5v-7.2"
          stroke="currentColor"
          stroke-linecap="round"
          stroke-width="1.8"
        />
        <path
          d="M12 13.3c0-3.4-2.8-6.2-6.2-6.2 0 3.4 2.8 6.2 6.2 6.2Z"
          fill="currentColor"
          opacity="0.7"
        />
        <path
          d="M12 11.1c0-3.4 2.8-6.2 6.2-6.2 0 3.4-2.8 6.2-6.2 6.2Z"
          fill="currentColor"
        />
      </svg>
    </span>
  );
}

export function BrandLockup() {
  return (
    <a
      aria-label="Studdy Buddy home"
      class="flex items-center gap-2.5 rounded-lg outline-none focus-visible:ring-3 focus-visible:ring-ring/40"
      href="/"
    >
      <BrandMark />
      <span class="text-[0.95rem] font-semibold tracking-[-0.015em] text-ink">
        Studdy Buddy
      </span>
    </a>
  );
}
