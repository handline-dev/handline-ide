// What is left over time, as Usage's charts draw it: the recorded line to now, the guess after it (dashed), each reset dotted, the
// time under it and, under the pointer, the point read.
import { dateTime } from '@handline/app-core/shared';
import { axisTicks, leftPath, shownLeft, topLabels } from '@handline/app-core/usage';
import { RotateCcw } from 'lucide-react';
import { useEffect, useRef, useState, type PointerEvent, type ReactNode } from 'react';

const W = 560;
const H = 160;
/** The room a tick's word is given, in pixels. */
const TICK_PX = 40;
const THIN = { vectorEffect: 'non-scaling-stroke' } as const;

type Level = { at: string; left: number | null };
type Known = { at: string; left: number };
/** A reset: `read` is said with the point under the pointer, `top` over the chart. */
export type PlotReset = { at: string; read?: string; top?: string };

const known = (p: Level): p is Known => p.left !== null;

/** An element's width in pixels, 0 until it is measured. */
function useWidth() {
  const ref = useRef<HTMLDivElement>(null);
  const [width, setWidth] = useState(0);
  useEffect(() => {
    if (!ref.current) return;
    const seen = new ResizeObserver(([e]) => setWidth(e.contentRect.width));
    seen.observe(ref.current);
    return () => seen.disconnect();
  }, []);
  return [ref, width] as const;
}

interface LeftPlotProps {
  label: string;
  height: 'h-40' | 'h-60';
  /** Only the frame (gridlines, the axis's room), before the read: no now line and no day names. */
  frame?: boolean;
  from: number;
  to: number;
  now: string;
  line: Level[];
  guess: Level[];
  /** The recorded points the pointer reads, when not the line's own. */
  read?: Level[];
  resets: PlotReset[];
  /** Drawn over the chart, in its box. */
  children?: ReactNode;
}

export function LeftPlot({ label, height, frame, from, to, now, line, guess, read = line, resets, children }: LeftPlotProps) {
  const [box, width] = useWidth();
  const [cursor, setCursor] = useState<number | null>(null);
  const part = (at: string) => (to === from ? 0 : (Date.parse(at) - from) / (to - from));
  const x = (at: string) => part(at) * W;
  const y = (p: number) => H - (p / 100) * H;
  const inSpan = resets.filter((r) => Date.parse(r.at) >= from && Date.parse(r.at) <= to);
  const points = [
    ...read.filter(known).map((p) => ({ ...p, guess: false })),
    ...guess.filter(known).flatMap((p) => (Date.parse(p.at) > Date.parse(now) ? [{ ...p, guess: true }] : [])),
  ];
  const near =
    cursor === null || !points.length ? null : points.reduce((b, p) => (Math.abs(x(p.at) - cursor) < Math.abs(x(b.at) - cursor) ? p : b));
  // Resets near the pointer (within 2% of the span) are read with the point.
  const nearResets =
    cursor === null ? [] : inSpan.filter((r) => r.read && Math.abs(x(r.at) - cursor) <= W * 0.02).sort((a, b) => a.at.localeCompare(b.at));
  const path = (pts: Level[]) => leftPath({ points: pts.filter(known), from, to, w: W, h: H });
  const scrub = (e: PointerEvent<HTMLDivElement>) => {
    const r = e.currentTarget.getBoundingClientRect();
    const at = ((e.clientX - r.left) / (r.width || 1)) * W;
    const inside = Math.min(W, Math.max(0, at));
    setCursor(inside);
  };
  const marks = inSpan.flatMap((r) => (r.top ? [{ at: r.at, text: r.top }] : []));
  const ticks = frame ? [] : axisTicks(from, to, marks.length ? Math.floor(width / TICK_PX) : undefined);
  return (
    <div className="relative pl-10">
      <div ref={box} className="relative" onPointerMove={scrub} onPointerDown={scrub} onPointerLeave={() => setCursor(null)}>
        <svg
          viewBox={`0 0 ${W} ${H}`}
          preserveAspectRatio="none"
          className={`${height} w-full overflow-visible`}
          role="img"
          aria-label={label}
        >
          {[0, 50, 100].map((g) => (
            <line key={g} x1={0} x2={W} y1={y(g)} y2={y(g)} stroke="var(--border)" style={THIN} />
          ))}
          {inSpan.map((r) => (
            <line
              key={`${r.read ?? ''}${r.at}`}
              x1={x(r.at)}
              x2={x(r.at)}
              y1={0}
              y2={H}
              stroke="var(--muted)"
              strokeDasharray="1 3"
              style={THIN}
            />
          ))}
          <path d={leftPath({ points: line, from, to, w: W, h: H })} fill="none" stroke="var(--accent)" strokeWidth={2} style={THIN} />
          <path d={path(guess)} fill="none" stroke="var(--accent)" strokeWidth={2} strokeDasharray="5 4" style={THIN} />
          {!frame && <line x1={x(now)} x2={x(now)} y1={0} y2={H} stroke="var(--fg)" strokeWidth={2} style={THIN} />}
          {near && <line x1={x(near.at)} x2={x(near.at)} y1={0} y2={H} stroke="var(--muted)" style={THIN} />}
        </svg>
        {(frame ? [] : topLabels({ marks, now: Date.parse(now), from, to, width })).map((l) => (
          <span
            key={`${l.text}${l.x}`}
            className={`absolute -top-5 -translate-x-1/2 text-xs whitespace-nowrap tabular-nums ${l.now && marks.length ? 'text-fg' : 'text-muted'}`}
            style={{ left: l.x }}
          >
            {l.text}
          </span>
        ))}
        {/* The point under the pointer, read beside it at its height: no room is kept for it under the plot. */}
        {near && (
          <span
            aria-live="polite"
            className="pointer-events-none absolute z-10 rounded-md border border-border bg-bg px-2 py-1 text-xs whitespace-nowrap text-fg shadow-popover"
            style={{
              left: `${part(near.at) * 100}%`,
              top: `${100 - near.left}%`,
              transform: `translate(${part(near.at) > 0.7 ? 'calc(-100% - 8px)' : '8px'}, -50%)`,
            }}
          >
            <span className="block">
              {dateTime(near.at)} · {shownLeft(near.left)}% left
              {near.guess && <span className="text-muted"> (guess)</span>}
            </span>
            {nearResets.map((r) => (
              <span key={`${r.read}${r.at}`} className="flex items-center gap-1 text-muted">
                <RotateCcw size={11} className="shrink-0" />
                {r.read}
              </span>
            ))}
          </span>
        )}
        {[0, 50, 100].map((g) => (
          <span
            key={g}
            className="absolute -left-10 w-8 -translate-y-1/2 text-right text-xs text-muted tabular-nums"
            style={{ top: `${100 - g}%` }}
          >
            {g}%
          </span>
        ))}
        {children}
      </div>
      <div className="relative mt-2 h-5 text-xs text-muted">
        {ticks.map((t) => (
          <span key={t.at} className="absolute -translate-x-1/2" style={{ left: `${((t.at - from) / (to - from || 1)) * 100}%` }}>
            {t.label}
          </span>
        ))}
      </div>
    </div>
  );
}
