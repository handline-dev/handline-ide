import type { Activity } from '#src/layout/agentList.ts';
import { Circle, CircleAlert, CircleHelp, Clock, LoaderCircle } from 'lucide-react';
import { useEffect, useRef, useState, type ReactNode } from 'react';

/** Every mark's circle is the same size, so the rows line up whichever state they show. */
const SIZE = 14;

// @sort-keys
export const LABEL: Record<Activity, string> = {
  asleep: 'Asleep',
  error: 'Needs attention',
  held: 'Waiting',
  resting: 'On',
  waking: 'Starting',
  working: 'Working',
  you: 'Your turn',
};

/** An agent's mark, in the sidebar row and at its chat's top: red only for a real fault; a wait by design is a calm clock. */
const activityIcon: Record<Activity, ReactNode> = {
  // An arc turning at a steady size.
  working: <LoaderCircle size={SIZE} strokeWidth={3.5} className="animate-spin text-working" />,
  // Starting: the asleep ring, turning.
  waking: <Circle size={SIZE} strokeWidth={3.5} strokeDasharray="3 4.85" className="spin-slow text-working" />,
  // Asleep is a dashed ring; on and resting, a solid one.
  asleep: <Circle size={SIZE} strokeWidth={3.5} strokeDasharray="3 4.85" className="text-idle" />,
  you: <CircleHelp size={SIZE} className="text-waiting" />,
  held: <Clock size={SIZE} className="text-idle" />,
  error: <CircleAlert size={SIZE} className="text-fault" />,
  resting: <Circle size={SIZE} strokeWidth={3.5} className="text-idle" />,
};

/** The mark, with its state's name on hover and for a screen reader. */
export function ActivityIcon({ act }: { act: Activity }) {
  const box = useRef<HTMLSpanElement>(null);
  const seen = useOnScreen(box, act === 'working' || act === 'waking');
  return (
    <span
      ref={box}
      title={LABEL[act]}
      role="img"
      aria-label={LABEL[act]}
      // A turning mark scrolled out of sight stops: an SVG's turn repaints every frame, which a long list pays for while idle.
      className={`inline-grid place-items-center ${seen ? '' : '[&_*]:[animation-play-state:paused]'}`}
    >
      {activityIcon[act]}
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
