// Content that opens, closes or arrives in the flow grows from no height to its own, so what is below it moves instead of jumping.
import { AnimatePresence, PresenceContext, motion, useReducedMotion } from 'framer-motion';
import { Children, isValidElement, type ReactNode } from 'react';
import { instant, spring } from '#src/motion.ts';

/** One block that grows in and shrinks out; put it under an AnimatePresence. `appear` grows it on its first draw too; `move`
 *  slides it to its new place when the rows around it come or go. */
export function Grow({
  children,
  className,
  appear = true,
  move = false,
}: {
  children: ReactNode;
  className?: string;
  appear?: boolean;
  move?: boolean;
}) {
  const still = useReducedMotion();
  return (
    <motion.div
      layout={move && !still ? 'position' : false}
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

/** A keyed list whose rows already there when it is drawn just show, each row added later grows in, a row removed shrinks out,
 *  and the rest slide to their new places: every list a person acts on draws its rows through it. */
export function GrowList({ children, rowClassName }: { children: ReactNode; rowClassName?: string }) {
  return (
    <AnimatePresence initial={false}>
      {Children.toArray(children).map((c) =>
        isValidElement(c) ? (
          <Grow key={c.key} className={rowClassName} move>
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

/** The column's gap, taken back outside and given again inside what shrinks. */
const GAP = { 0: ['', ''], 4: ['-mt-4', 'pt-4'], 6: ['-mt-6', 'pt-6'] } as const;

/** A block that comes or goes by itself while a person looks, in a column with `gap` between its blocks: it grows in and shrinks out, its
 *  gap with it. Keep it drawn and pass the block or nothing; one there at the first draw just shows. */
export function Appearing({ children, gap = 0, className = '' }: { children: ReactNode; gap?: keyof typeof GAP; className?: string }) {
  const [out, inside] = GAP[gap];
  return (
    <div className={`${out} ${className} empty:hidden`}>
      <Unfold open={!!children} className={inside}>
        {children}
      </Unfold>
    </div>
  );
}

/** Inside a container that fades or slides out as a whole (a town window, Settings, a modal's page): what it holds leaves with it as it is
 *  drawn. Without this, every block in it that shrinks out (Grow, a card) would shrink too as the container leaves, and a chat scrolled to
 *  its end would scroll as it closes. A block's own AnimatePresence still runs its exit. */
export function LeavesWhole({ children }: { children: ReactNode }) {
  return <PresenceContext.Provider value={null}>{children}</PresenceContext.Provider>;
}
