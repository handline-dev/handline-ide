// What is left over time, as Usage's charts draw it: each recorded line to now, the guess after it (dashed), each reset dotted, the
// time under it and, under the pointer, what every line reads there.
import { axisTicks, leftPath, topLabels } from '@handline/app-core/usage';
import { useState, type PointerEvent, type ReactNode } from 'react';
import { levelAt } from '#src/usage/levelAt.ts';
import type { Unread } from '#src/usage/toolOutlook.ts';
import { PlotReading } from '#src/usage/PlotReading.tsx';
import { useWidth } from '#src/usage/useWidth.ts';

const W = 560;
const H = 160;
/** The room a tick's word is given, in pixels. */
const TICK_PX = 40;
const THIN = { vectorEffect: 'non-scaling-stroke' } as const;

type Level = { at: string; left: number | null };
type Known = { at: string; left: number };
/** A reset: `read` is said with the point under the pointer, `top` over the chart. */
export type PlotReset = { at: string; read?: string; top?: string };

/** One tool's line. `unread` is what is only carried on between its readings (grey), and `read` the points the pointer reads. */
export interface PlotLine {
  vendor: string;
  color: string;
  line: Level[];
  unread?: Unread[];
  guess: Level[];
  read: Level[];
}

const known = (p: Level): p is Known => p.left !== null;

interface LeftPlotProps {
  label: string;
  height: 'h-40' | 'h-60';
  /** Only the frame (gridlines, the axis's room), before the read: no now line and no day names. */
  frame?: boolean;
  from: number;
  to: number;
  now: string;
  lines: PlotLine[];
  resets: PlotReset[];
  /** Drawn over the chart, in its box. */
  children?: ReactNode;
}

export function LeftPlot({ label, height, frame, from, to, now, lines, resets, children }: LeftPlotProps) {
  const [box, width] = useWidth();
  const [cursor, setCursor] = useState<number | null>(null);
  const part = (at: string) => (to === from ? 0 : (Date.parse(at) - from) / (to - from));
  const x = (at: string) => part(at) * W;
  const y = (p: number) => H - (p / 100) * H;
  const inSpan = resets.filter((r) => Date.parse(r.at) >= from && Date.parse(r.at) <= to);
  const isGuess = (at: string) => Date.parse(at) > Date.parse(now);
  const read = lines.map((l) => ({ vendor: l.vendor, points: [...l.read, ...l.guess.filter((p) => isGuess(p.at))] }));
  const points = read.flatMap((l) => l.points.filter(known));
  const near =
    cursor === null || !points.length ? null : points.reduce((b, p) => (Math.abs(x(p.at) - cursor) < Math.abs(x(b.at) - cursor) ? p : b));
  const readings = near
    ? read.flatMap((l) => {
        const left = levelAt(l.points, near.at);
        const since = (lines.find((x) => x.vendor === l.vendor)?.unread ?? []).find(
          (u) => Date.parse(u.from) < Date.parse(near.at) && Date.parse(near.at) <= Date.parse(u.to),
        );
        return left === null ? [] : [{ vendor: l.vendor, left, since: since?.read }];
      })
    : [];
  // Resets near the pointer (within 2% of the span) are read with the point.
  const nearResets = inSpan
    .filter((r) => cursor !== null && Math.abs(x(r.at) - cursor) <= W * 0.02)
    .sort((a, b) => a.at.localeCompare(b.at))
    .flatMap((r) => r.read ?? []);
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
          {lines.map((l) => (
            <Line key={l.vendor} l={l} from={from} to={to} />
          ))}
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
        {children}
        {/* The point under the pointer, read beside it at its height: no room is kept for it under the plot. */}
        {near && (
          <PlotReading
            at={near.at}
            guess={isGuess(near.at)}
            part={part(near.at)}
            readings={readings}
            several={lines.length > 1}
            resets={nearResets}
          />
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

function Line({ l, from, to }: { l: PlotLine; from: number; to: number }) {
  const path = (points: Level[]) => leftPath({ points, from, to, w: W, h: H });
  const stroke = { fill: 'none', stroke: l.color, strokeWidth: 2, style: THIN };
  return (
    <>
      <path d={path(l.line)} {...stroke} />
      {(l.unread ?? []).map((u) => (
        <path
          key={u.from}
          d={path([
            { at: u.from, left: u.left },
            { at: u.to, left: u.left },
          ])}
          {...stroke}
          stroke="var(--muted)"
        />
      ))}
      <path d={path(l.guess.filter(known))} {...stroke} strokeDasharray="5 4" />
    </>
  );
}
