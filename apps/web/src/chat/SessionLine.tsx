import { useId, type ReactNode } from 'react';
import { clockTime } from '@handline/app-core/shared';

/** A thin wave across the row, drawn by one repeating SVG tile so it fills any width. */
function Wave() {
  const id = useId();
  return (
    <svg aria-hidden className="h-1.5 min-w-0 flex-1 text-border" preserveAspectRatio="none">
      <defs>
        <pattern id={id} width="12" height="6" patternUnits="userSpaceOnUse">
          <path d="M0 3 Q3 0 6 3 Q9 6 12 3" fill="none" stroke="currentColor" strokeWidth="1" />
        </pattern>
      </defs>
      <rect width="100%" height="100%" fill={`url(#${id})`} />
    </svg>
  );
}

/** Where the agent started a new session or moved, a mark of its own between the steps: `icon` and `why` said, the time on hover; a click opens the details when there are any. */
export function SessionLine({ at, icon, why, onOpen }: { at: string; icon: ReactNode; why: string; onOpen?: () => void }) {
  const hint = `${why} · ${clockTime(at)}`;
  const words = 'flex shrink-0 items-center gap-1.5 px-2 text-xs text-fg';
  const label = (
    <>
      <span aria-hidden className="text-muted">
        {icon}
      </span>
      {why}
    </>
  );
  return (
    <div className="-mt-2 mb-6 flex h-6 items-center gap-2 text-muted">
      <Wave />
      {onOpen ? (
        <button
          type="button"
          title={hint}
          aria-label={hint}
          onClick={onOpen}
          className={`${words} rounded-sm hover:underline focus-visible:ring-2 focus-visible:ring-accent`}
        >
          {label}
        </button>
      ) : (
        <span title={hint} className={words}>
          {label}
        </span>
      )}
      <Wave />
    </div>
  );
}
