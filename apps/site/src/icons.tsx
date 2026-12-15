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
