import { ACTIVITY_WORD, type Activity } from '@handline/app-core/shared';
import { STATE } from '#src/ui/taskLook.tsx';
import { useRest } from '#src/layout/useRest.ts';
import { useEffect, useRef, useState } from 'react';

/** Every mark's box is the same size, so the rows line up whichever state they show. */
const SIZE = 14;

/** What the one circle shows: a dot is a stroke as wide as its radius around half of it, so a dot opens into a ring by moving only
 *  `r` and its stroke, and both transition. A held wait shows as rest: its reason is in the hover card. */
type Look = 'none' | 'pulse' | 'dot' | 'idle' | 'ask' | 'fault';
const shape: Record<Look, { r: number; w: number; tone: string }> = {
  none: { r: 0, w: 0, tone: 'text-idle' },
  pulse: { r: 1.25, w: 2.5, tone: 'text-working' },
  dot: { r: 3.25, w: 6.5, tone: 'text-working' },
  idle: { r: 3.25, w: 6.5, tone: 'text-idle' },
  ask: { r: 8.9, w: 2.2, tone: 'text-waiting' },
  fault: { r: 8.9, w: 2.2, tone: 'text-fault' },
};
const GLYPH: Partial<Record<Look, string[]>> = {
  fault: ['M12 7v6', 'M12 17h.01'],
};

function lookOf(act: Activity, warm: boolean): Look {
  if (act === 'waking') return 'pulse';
  if (act === 'working') return 'dot';
  if (act === 'you') return 'ask';
  if (act === 'error') return 'fault';
  return act === 'resting' && warm ? 'idle' : 'none';
}

/** The mark, with its state's name on hover and for a screen reader. `cacheUntil`: an agent at rest, its session closed or
 *  not, keeps a grey dot while its prompt cache is warm, and the dot shrinks away when it ends. */
export function ActivityIcon({ act: given, cacheUntil }: { act: Activity; cacheUntil?: string | null }) {
  const box = useRef<HTMLSpanElement>(null);
  const act = useRest(given, cacheUntil);
  const look = lookOf(act, !!cacheUntil);
  const seen = useOnScreen(box, look === 'pulse');
  const s = shape[look];
  const glyph = GLYPH[look];
  if (look === 'ask') return <YourTurnMark title={ACTIVITY_WORD[act]} />;
  return (
    <span
      ref={box}
      title={ACTIVITY_WORD[act]}
      role="img"
      aria-label={ACTIVITY_WORD[act]}
      // A moving mark scrolled out of sight stops, so a long list pays nothing for it.
      className={`inline-grid place-items-center transition-colors duration-500 motion-reduce:transition-none ${s.tone} ${seen ? '' : '[&_*]:[animation-play-state:paused]'}`}
    >
      <svg width={SIZE} height={SIZE} viewBox="0 0 24 24" aria-hidden className="overflow-visible">
        <circle
          cx={12}
          cy={12}
          fill="none"
          stroke="currentColor"
          className={`agent-mark ${look === 'pulse' ? 'agent-mark-pulse' : ''}`}
          style={{ r: s.r, strokeWidth: s.w }}
        />
        {Object.entries(GLYPH).map(([k, paths]) =>
          paths.map((d) => (
            <path
              key={k + d}
              d={d}
              pathLength={1}
              fill="none"
              stroke="currentColor"
              strokeWidth={2.2}
              strokeLinecap="round"
              strokeDasharray="1 1"
              className={`agent-glyph ${glyph === paths ? 'agent-glyph-on' : ''}`}
            />
          )),
        )}
      </svg>
    </span>
  );
}

const Hand = STATE.waiting.icon;

/** Your turn: the Tasks state's Hand on an amber disc, the one mark for it in every list. */
export function YourTurnMark({ title = STATE.waiting.word }: { title?: string }) {
  return (
    <span
      title={title}
      role="img"
      aria-label={title}
      className="inline-grid place-items-center rounded-full bg-warning text-accent-fg"
      style={{ width: SIZE, height: SIZE }}
    >
      <Hand size={9} aria-hidden strokeWidth={2.5} />
    </span>
  );
}

/** Whether `el` is in view; always true when `watch` is off. */
function useOnScreen(el: React.RefObject<HTMLElement | null>, watch: boolean) {
  const [seen, setSeen] = useState(true);
  useEffect(() => {
    const node = el.current;
    if (!watch || !node) return;
    const io = new IntersectionObserver(([e]) => setSeen(e.isIntersecting));
    io.observe(node);
    return () => io.disconnect();
  }, [el, watch]);
  return seen || !watch;
}
