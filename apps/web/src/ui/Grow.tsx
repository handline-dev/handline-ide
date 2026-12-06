// Content that opens, closes or arrives in the flow grows from no height to its own, so what is below it moves instead of jumping.
import { AnimatePresence, motion, useReducedMotion } from 'framer-motion';
import { Children, isValidElement, type ReactNode } from 'react';
import { instant, spring } from '#src/motion.ts';

/** One block that grows in and shrinks out; put it under an AnimatePresence. `appear` grows it on its first draw too. */
export function Grow({ children, className, appear = true }: { children: ReactNode; className?: string; appear?: boolean }) {
  const still = useReducedMotion();
  return (
    <motion.div
      initial={appear ? { height: 0, opacity: 0 } : false}
      animate={{ height: 'auto', opacity: 1 }}
      exit={{ height: 0, opacity: 0 }}
      transition={still ? instant : spring}
      className="overflow-hidden"
    >
      <div className={className}>{children}</div>
    </motion.div>
  );
}

/** A keyed list whose rows already there when it is drawn just show, and each row added later grows in. */
export function GrowList({ children, rowClassName }: { children: ReactNode; rowClassName?: string }) {
  return (
    <AnimatePresence initial={false}>
      {Children.toArray(children).map((c) =>
        isValidElement(c) ? (
          <Grow key={c.key} className={rowClassName}>
            {c}
          </Grow>
        ) : null,
      )}
    </AnimatePresence>
  );
}

/** Content shown while `open`, growing in and shrinking out in place. */
export function Unfold({ open, children, className }: { open: boolean; children: ReactNode; className?: string }) {
  return <AnimatePresence initial={false}>{open && <Grow className={className}>{children}</Grow>}</AnimatePresence>;
}
