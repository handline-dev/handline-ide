// How a window comes into the town and leaves it (FloatWindow.tsx, NearWindow.tsx): a little from its side out of a blur, and back
// the same way, easing in so the start shows.
import { AnimatePresence, motion, useIsPresent, useReducedMotion, type Variants } from 'framer-motion';
import type { ReactNode } from 'react';
import type { Side } from '#src/town/windows.ts';

/** How far a closed window sits off its place toward its side, and how blurred, in px. */
const [SHUT_BY, SHUT_BLUR] = [36, 12];
/** Open: no blur left at the end, as a filter would place its fixed children (the Quote button) by the window, not the viewport. */
const OPEN = { opacity: 1, x: 0, filter: 'blur(0px)', transitionEnd: { filter: 'none' } };

export function useArrive(side: Side) {
  const still = useReducedMotion();
  const shut = still ? { opacity: 0 } : { opacity: 0, x: (side === 'left' ? -1 : 1) * SHUT_BY, filter: `blur(${SHUT_BLUR}px)` };
  return {
    shut,
    open: OPEN,
    leave: { ...shut, transition: { duration: 0.3, ease: [0.4, 0, 0.6, 1] as const } },
    transition: { duration: 0.32, ease: [0.2, 0.8, 0.2, 1] as const },
  };
}

/** `children` comes and goes as a window at `side` does; `instant`: it goes at once, what takes its place being there already. */
export function Arriving({ side, instant, children }: { side: Side; instant: boolean; children: ReactNode }) {
  const { shut, open, leave, transition } = useArrive(side);
  const variants: Variants = { shut, open, gone: (at: boolean) => (at ? { opacity: 0, transition: { duration: 0 } } : leave) };
  return (
    <AnimatePresence custom={instant}>
      {children && (
        <motion.div
          key="up"
          custom={instant}
          variants={variants}
          initial="shut"
          animate="open"
          exit="gone"
          transition={transition}
          className="pointer-events-none absolute inset-0 z-40"
        >
          <Leaving>{children}</Leaving>
        </motion.div>
      )}
    </AnimatePresence>
  );
}

/** On its way out it takes no press and no key. */
function Leaving({ children }: { children: ReactNode }) {
  const here = useIsPresent();
  return (
    <div inert={!here} className="contents">
      {children}
    </div>
  );
}
