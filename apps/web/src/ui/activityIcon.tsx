import { ACTIVITY_WORD, type Activity } from '#src/layout/agentList.ts';
import { CircleAlert, CircleHelp, Clock } from 'lucide-react';
import { useEffect, useRef, useState, type ReactNode } from 'react';

/** Every mark's circle is the same size, so the rows line up whichever state they show. */
const SIZE = 14;

/** The quiet states share one dot, so a move between them is a colour and fill transition, never a swap: none asleep or resting, a fading hollow ring starting, a breathing solid dot working. */
const dotLook: Partial<Record<Activity, string>> = {
  working: 'dot-breath fill-current stroke-current text-working',
  waking: 'dot-fade fill-transparent stroke-current text-working',
  asleep: 'fill-transparent stroke-transparent',
  resting: 'fill-transparent stroke-transparent',
};

/** Red only for a real fault; a wait by design is a calm clock. */
const activityIcon: Partial<Record<Activity, ReactNode>> = {
  you: <CircleHelp size={SIZE} className="text-waiting" />,
  held: <Clock size={SIZE} className="text-idle" />,
  error: <CircleAlert size={SIZE} className="text-fault" />,
};

function Dot({ act }: { act: Activity }) {
  return (
    <svg width={SIZE} height={SIZE} viewBox="0 0 14 14" aria-hidden>
      <circle cx={7} cy={7} r={3.5} strokeWidth={1.5} className={`transition-colors duration-300 ${dotLook[act] ?? ''}`} />
    </svg>
  );
}

/** The mark, with its state's name on hover and for a screen reader. */
export function ActivityIcon({ act }: { act: Activity }) {
  const box = useRef<HTMLSpanElement>(null);
  const seen = useOnScreen(box, act === 'working' || act === 'waking');
  return (
    <span
      ref={box}
      title={ACTIVITY_WORD[act]}
      role="img"
      aria-label={ACTIVITY_WORD[act]}
      // A moving mark scrolled out of sight stops, so a long list pays nothing for it.
      className={`inline-grid place-items-center ${seen ? '' : '[&_*]:[animation-play-state:paused]'}`}
    >
      {activityIcon[act] ?? <Dot act={act} />}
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
