import { windowRead } from '@handline/app-core/usage';
import type { Window } from '@handline/client';
import { Clock } from 'lucide-react';
import type { ReactNode } from 'react';
import { useNow } from '@handline/app-react';
import { toneFill, type Tone } from '#src/ui/Meter.tsx';

/** How long until `iso`, short: 45m, 3h 10m, 2d 4h. */
export function until(iso: string | null, now = Date.now()): string | null {
  if (!iso) return null;
  const m = Math.max(0, Math.round((Date.parse(iso) - now) / 60_000));
  if (m < 60) return `${m}m`;
  const h = Math.floor(m / 60);
  if (h < 24) return `${h}h ${m % 60}m`;
  return `${Math.floor(h / 24)}d ${h % 24}h`;
}

/** An account's week: amber only when it runs out before its reset while its tool's accounts together run short too (`weekShort`), since the
 *  nearest reset is spent first on purpose and one account running out is no problem while the others have room. */
export const weekTone = (w: Pick<Window, 'outlook'> | null | undefined, weekShort: boolean): Tone => {
  const tone = outlookTone(w);
  return tone === 'warn' && !weekShort ? 'ok' : tone;
};

/** A window's colour from the daemon's verdict at its pace (Window.outlook): red with nothing left, amber when it runs out before its reset. */
export const outlookTone = (w: Pick<Window, 'outlook'> | null | undefined): Tone =>
  w?.outlook === 'out' ? 'bad' : w?.outlook === 'short' ? 'warn' : 'ok';

/** One usage window as a bar: its name, how much is used, and when it resets (under the bar when `stacked`). A thin mark on it is where now stands in the
 * window (`span` long, ending at its reset): use left of the mark is ahead of time, right of it is room. */
export function UsageBar({
  name,
  w,
  span,
  age,
  stacked,
  none,
  foot,
  lead,
  tone: shownTone,
  fill,
}: {
  name: string;
  /** In place of the window's own verdict (an account's week reads amber only while its tool's accounts together run short). */
  tone?: Tone;
  /** The bar's colour class while nothing is wrong, in place of the accent. */
  fill?: string;
  /** Said under a stacked bar in place of when it resets (an account's guessed week loss names its reset itself). */
  foot?: ReactNode;
  /** Said in amber before a stacked bar's figure: how far the window runs ahead of its pace. */
  lead?: string | null;
  /** The account has no such window at all (an Ultra's 5-hour): said in words, with no bar; `true` is "No limit". */
  none?: boolean | string;
  w: Window | null;
  span: number;
  age?: number | null;
  stacked?: boolean;
}) {
  const clock = useNow();
  if (none) return <NoWindow name={name} word={none === true ? 'No limit' : none} stacked={stacked} />;
  const read = windowRead(w, age, clock);
  // No window open since the last one ended: nothing used yet, a known 0%.
  const pct = read.kind === 'pct' ? read.pct : read.kind === 'not-open' ? 0 : null;
  const tone = shownTone ?? outlookTone(w);
  const high = pct != null && tone !== 'ok';
  const resets = until(w?.resets_at ?? null, clock);
  const left = w?.resets_at ? Date.parse(w.resets_at) - clock : null;
  // Not current: the number is old or its window already ended. Said only on hover; the clock icon and a faded bar show it.
  const stale =
    read.kind === 'ended' ? 'Not current · reading again' : read.kind === 'pct' && read.ago ? `Not current · ${read.ago}` : null;
  // A stacked bar with no reading says so under it; one in a line has only its figure's place.
  const unread = read.kind === 'none';
  const now = left == null || pct == null ? null : Math.min(100, Math.max(0, (1 - left / span) * 100));
  return (
    <div className="flex flex-col gap-1">
      <div className="flex justify-between gap-2 text-xs">
        <span className="shrink-0 text-muted">{name}</span>
        <span className="truncate whitespace-nowrap text-fg tabular-nums">
          {stacked && lead && <span className="text-warning-text">{`${lead} · `}</span>}
          {stale && (
            <span role="img" aria-label={stale} className="mr-1 inline-flex align-middle text-muted" title={stale}>
              <Clock size={12} aria-hidden />
            </span>
          )}
          {pct != null ? `${pct}%` : read.kind === 'ended' ? '–' : !stacked && 'no reading'}
          {!stacked && pct != null && resets && <span className="text-muted">{` · resets in ${resets}`}</span>}
        </span>
      </div>
      <div className={`relative h-1.5 rounded-full bg-border ${stale ? 'bar-stale' : ''}`}>
        <div
          className={`h-full rounded-full ${tone === 'ok' && fill ? fill : toneFill(tone)} ${stale ? 'opacity-40' : ''}`}
          style={{ width: `${Math.min(100, pct ?? 0)}%` }}
        />
        {now != null && (
          <div
            className="absolute -top-0.5 -bottom-0.5 w-px bg-fg"
            style={{ left: `${now}%` }}
            title={`Now: ${Math.round(now)}% of the window gone`}
          />
        )}
      </div>
      {stacked && (
        <span
          className={`min-h-4 truncate text-xs ${high ? 'text-warning-text' : 'text-muted'}`}
          title={typeof foot === 'string' ? foot : undefined}
        >
          {unread ? 'No reading yet' : (foot ?? (pct != null && resets ? `resets in ${resets}` : ''))}
        </span>
      )}
    </div>
  );
}

function NoWindow({ name, word, stacked }: { name: string; word: string; stacked?: boolean }) {
  return (
    <div className="flex flex-col gap-1">
      <div className="flex justify-between gap-6 text-xs">
        <span className="text-muted">{name}</span>
        <span className="whitespace-nowrap text-muted">{word}</span>
      </div>
      <div className="h-1.5" />
      {stacked && <span className="min-h-4" />}
    </div>
  );
}
