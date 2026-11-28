import type { Activity } from '#src/layout/agentList.ts';
import { Circle, CircleAlert, CircleHelp, Clock, LoaderCircle } from 'lucide-react';
import { useEffect, useRef, useState, useSyncExternalStore, type ReactNode } from 'react';

/** Every mark's circle is the same size, so the rows line up whichever state they show. */
const SIZE = 14;

const LABEL: Record<Activity, string> = {
  working: 'Working',
  waking: 'Starting',
  asleep: 'Asleep',
  you: 'Needs you',
  held: 'Waiting',
  error: 'Needs attention',
  resting: 'On',
};

/** An agent's mark, in the sidebar row and at its chat's top: red only for a real fault; a wait by design is a calm clock. */
const activityIcon: Record<Activity, ReactNode> = {
  // An arc turning at a steady size.
  working: <LoaderCircle size={SIZE} strokeWidth={3.5} className="animate-spin text-success" />,
  // Starting: the asleep ring, turning.
  waking: <Circle size={SIZE} strokeWidth={3.5} strokeDasharray="3 4.85" className="spin-slow text-success" />,
  // Asleep is a dashed ring; on and resting, a solid one.
  asleep: <Circle size={SIZE} strokeWidth={3.5} strokeDasharray="3 4.85" className="text-muted" />,
  you: <CircleHelp size={SIZE} className="text-warning" />,
  held: <Clock size={SIZE} className="text-muted" />,
  error: <CircleAlert size={SIZE} className="text-danger" />,
  resting: <Circle size={SIZE} strokeWidth={3.5} className="text-muted" />,
};

/** The mark, with its state's name on hover and for a screen reader. */
export function ActivityIcon({ act }: { act: Activity }) {
  const box = useRef<HTMLSpanElement>(null);
  const inView = useOnScreen(box, act === 'working' || act === 'waking');
  const active = useWindowActive();
  const seen = inView && active;
  return (
    <span
      ref={box}
      title={LABEL[act]}
      role="img"
      aria-label={LABEL[act]}
      // A turning mark stops while out of sight or while the window is not in use: an SVG's turn repaints every frame, paid for while idle.
      className={`inline-grid place-items-center ${seen ? '' : 'still'}`}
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
    const io = new IntersectionObserver(([e]) => setSeen(e!.isIntersecting));
    io.observe(node);
    return () => io.disconnect();
  }, [el, watch]);
  return seen || !watch;
}

const subscribe = (cb: () => void) => {
  window.addEventListener('focus', cb);
  window.addEventListener('blur', cb);
  document.addEventListener('visibilitychange', cb);
  return () => {
    window.removeEventListener('focus', cb);
    window.removeEventListener('blur', cb);
    document.removeEventListener('visibilitychange', cb);
  };
};
/** The window has the focus and is shown. */
const useWindowActive = () => useSyncExternalStore(subscribe, () => document.hasFocus() && !document.hidden);
