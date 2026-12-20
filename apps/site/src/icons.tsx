const props = {
  width: 16,
  height: 16,
  viewBox: '0 0 16 16',
  fill: 'none',
  stroke: 'currentColor',
  strokeWidth: 1.8,
  strokeLinecap: 'round',
  strokeLinejoin: 'round',
  'aria-hidden': true,
} as const;

export const DownloadIcon = () => (
  <svg {...props}>
    <path d="M8 2v9M4 7l4 4 4-4M3 14h10" />
  </svg>
);

export const ArrowIcon = () => (
  <svg {...props}>
    <path d="M2.5 8h11M9 3.5 13.5 8 9 12.5" />
  </svg>
);

/** A > turned 90 degrees, so it points down. */
export const ChevronIcon = () => (
  <svg {...props}>
    <path d="M6 3.5 10.5 8 6 12.5" transform="rotate(90 8 8)" />
  </svg>
);

export const CopyIcon = () => (
  <svg {...props}>
    <rect x="5.5" y="5.5" width="8" height="8" rx="1.5" />
    <path d="M10.5 3.5V3A1 1 0 0 0 9.5 2h-6.5a1 1 0 0 0-1 1v6.5a1 1 0 0 0 1 1h.5" />
  </svg>
);

const line = { ...props, width: 18, height: 18, viewBox: '0 0 24 24', strokeWidth: 1.6 } as const;

/** The loop's steps, drawn as the app draws them. */
export const StarIcon = () => (
  <svg {...line}>
    <path d="m12 3 2.7 5.6 6.1.9-4.4 4.3 1 6.1L12 17l-5.4 2.9 1-6.1-4.4-4.3 6.1-.9z" />
  </svg>
);
export const TaskIcon = () => (
  <svg {...line}>
    <rect x="5" y="4" width="14" height="17" rx="2" />
    <path d="M9 4V3h6v1M9 13l2 2 4-4" />
  </svg>
);
export const AgentIcon = () => (
  <svg {...line}>
    <rect x="4" y="8" width="16" height="12" rx="2" />
    <path d="M12 4v4M9 14h.01M15 14h.01" />
  </svg>
);
export const ReadyIcon = () => (
  <svg {...line}>
    <circle cx="6" cy="6" r="2" />
    <circle cx="6" cy="18" r="2" />
    <circle cx="18" cy="18" r="2" />
    <path d="M6 8v8M18 16V9a3 3 0 0 0-3-3h-4m2-2-2 2 2 2" />
  </svg>
);
export const PersonIcon = () => (
  <svg {...line}>
    <circle cx="12" cy="8" r="4" />
    <path d="M4 21a8 8 0 0 1 16 0" />
  </svg>
);
export const BookIcon = () => (
  <svg {...props} width={13} height={13} viewBox="0 0 24 24">
    <path d="M4 5a2 2 0 0 1 2-2h14v16H6a2 2 0 0 0-2 2zM4 21V5" />
  </svg>
);

/** Claude Code's mark: Claude's spark, muted as the line it sits in. */
export const ClaudeMark = () => (
  <svg width={14} height={14} viewBox="0 0 24 24" aria-hidden fill="none" stroke="currentColor" strokeWidth={2.2} strokeLinecap="round">
    <path d="M12 3v18M3 12h18M5.6 5.6l12.8 12.8M18.4 5.6 5.6 18.4M8.5 3.8l7 16.4M15.5 3.8l-7 16.4" />
  </svg>
);

/** Codex's mark: a terminal prompt. */
export const CodexMark = () => (
  <svg {...props} width={14} height={14} viewBox="0 0 24 24">
    <rect x="3" y="4" width="18" height="16" rx="3" />
    <path d="m8 10 2 2-2 2M12 14h4" />
  </svg>
);
