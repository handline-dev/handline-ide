const OVER = { width: 'calc(100% + 2px)', height: 'calc(100% + 2px)' };
const BOX = { width: 'calc(100% - 1px)', height: 'calc(100% - 1px)' };

/** Drawn over a row's own 1px border (made transparent), filling clockwise with a download's share. */
export function BorderRing({ share }: { share: number }) {
  return (
    <svg className="pointer-events-none absolute -inset-px overflow-visible" style={OVER} aria-hidden>
      <rect x="0.5" y="0.5" style={BOX} rx="6" fill="none" strokeWidth="1" className="stroke-border" />
      <rect
        x="0.5"
        y="0.5"
        style={BOX}
        rx="6"
        fill="none"
        strokeWidth="1.5"
        pathLength={1}
        strokeDasharray="1"
        strokeDashoffset={1 - share}
        className="stroke-accent"
      />
    </svg>
  );
}

/** A circle around a small button that fills clockwise: how far a reading or a download is. */
export function RoundRing({ share, width = 2, tone = 'stroke-accent' }: { share: number; width?: number; tone?: string }) {
  return (
    <svg className="pointer-events-none absolute inset-0 -rotate-90" viewBox="0 0 28 28" aria-hidden>
      <circle cx="14" cy="14" r="13" fill="none" strokeWidth={width} className="stroke-border" />
      <circle
        cx="14"
        cy="14"
        r="13"
        fill="none"
        strokeWidth={width}
        pathLength={1}
        strokeDasharray="1"
        strokeDashoffset={1 - share}
        style={{ transition: 'stroke-dashoffset 300ms linear' }}
        className={tone}
      />
    </svg>
  );
}
