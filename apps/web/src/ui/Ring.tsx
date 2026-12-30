const R = 6;
const ROUND = 2 * Math.PI * R;
const clamp = (v: number) => Math.max(0, Math.min(1, v));

/** A 16 px progress ring: `value` (0..1) filled in the tone, and an optional `faint` share after it drawn faint and pulsing (a step under way). */
export function Ring({ value, tone = 'muted', faint = 0 }: { value: number; tone?: 'muted' | 'warning' | 'accent'; faint?: number }) {
  const arc = (from: number, len: number, className: string) => (
    <circle
      cx="8"
      cy="8"
      r={R}
      fill="none"
      strokeWidth="2"
      strokeDasharray={`${ROUND * clamp(len)} ${ROUND}`}
      strokeDashoffset={-ROUND * clamp(from)}
      className={className}
    />
  );
  const stroke = { muted: 'stroke-muted', warning: 'stroke-warning', accent: 'stroke-accent' }[tone];
  return (
    <svg viewBox="0 0 16 16" className="size-4 shrink-0 -rotate-90" aria-hidden>
      <circle cx="8" cy="8" r={R} fill="none" strokeWidth="2" className="stroke-border" />
      {faint > 0 && arc(value, faint, `${stroke} animate-pulse opacity-40`)}
      {value > 0 && arc(0, value, stroke)}
    </svg>
  );
}
