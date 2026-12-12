// A window floating over the town (Windows.tsx) in its place at the left or the right, the town's height less a gap above and below:
// its inner edge drags its width, and made big it covers the whole town until it is made small again.
import { motion, useMotionValue, type MotionValue } from 'framer-motion';
import { useLayoutEffect, useRef, type PointerEvent } from 'react';
import { Workspace, type Grip, type Dispatch, type IconFor } from '#src/Workspace.tsx';
import { holds, panes } from '#src/layout/tree.ts';
import { GAP, WIN_MIN, type Side, type Win } from '#src/town/windows.ts';

export function FloatWindow({
  win,
  side,
  wide,
  most,
  big,
  covered,
  focus,
  onFocus,
  dispatch,
  reopen,
  iconFor,
  grip,
  onWidth,
}: {
  win: Win;
  side: Side;
  /** Its width as drawn, in px, and the most its edge is dragged to. */
  wide: number;
  most: number;
  /** Made as big as the town: then this wide, in px. */
  big: number | null;
  /** Under the other window, made as big as the town: not drawn, so a web page in it hides too (tools/webPages.tsx). */
  covered: boolean;
  focus: string;
  onFocus: (pane: string) => void;
  dispatch: Dispatch;
  /** Opens the town's last close again. */
  reopen: () => void;
  iconFor: IconFor;
  grip: Grip;
  onWidth: (w: number) => void;
}) {
  // While its edge is dragged it follows the pointer by this, which draws without rendering the tabs again.
  const width = useMotionValue(wide);
  useLayoutEffect(() => width.set(big ?? wide), [big, wide, width]);
  const mine = holds(win.root, focus);
  // The other window has the keys: this one draws in the unfocused colours, as a pane beside the focused one does.
  const away = !!focus && !mine;
  return (
    <motion.div
      data-no-walk
      initial={{ opacity: 0, scale: 0.98 }}
      animate={{ opacity: 1, scale: 1 }}
      exit={{ opacity: 0, scale: 0.98 }}
      transition={{ duration: 0.14, ease: 'easeOut' }}
      onPointerDownCapture={() => onFocus(focus && mine ? focus : panes(win.root)[0].id)}
      // A layer of its own, which the town moving under it does not paint again. By opacity, not transform: a fixed child (the Quote button)
      // stays placed by the viewport.
      style={{ [side]: GAP, width, top: GAP, bottom: GAP, willChange: 'opacity' }}
      className={`absolute flex overflow-hidden rounded-md border border-border bg-bg shadow-xl ${big === null ? 'z-20' : 'z-30'} ${away ? 'unfocused' : ''} ${covered ? 'invisible' : ''}`}
    >
      <Workspace
        root={win.root}
        agent={null}
        focus={focus}
        onFocus={onFocus}
        dispatch={dispatch}
        reopenClosed={reopen}
        quiet={!mine}
        iconFor={iconFor}
        grip={grip}
      />
      {big === null && <Edge side={side} width={width} most={most} onDone={onWidth} />}
    </motion.div>
  );
}

/** A window's inner edge, dragged to widen or narrow it up to `most` px. */
function Edge({ side, width, most, onDone }: { side: Side; width: MotionValue<number>; most: number; onDone: (w: number) => void }) {
  const from = useRef<{ x: number; w: number } | null>(null);
  const drag = (e: PointerEvent) => {
    const s = from.current;
    if (!s) return;
    const d = e.clientX - s.x;
    const least = Math.min(WIN_MIN, s.w);
    const asked = Math.max(least, side === 'left' ? s.w + d : s.w - d);
    width.set(Math.min(most, asked));
  };
  const startResize = (e: PointerEvent<HTMLDivElement>) => {
    e.preventDefault();
    e.stopPropagation();
    e.currentTarget.setPointerCapture(e.pointerId);
    from.current = { x: e.clientX, w: width.get() };
    document.body.style.cursor = 'col-resize';
  };
  const endResize = () => {
    if (!from.current) return;
    from.current = null;
    document.body.style.cursor = '';
    onDone(width.get());
  };
  return (
    <div
      aria-hidden
      onPointerDown={startResize}
      onPointerMove={drag}
      onLostPointerCapture={endResize}
      className={`absolute inset-y-0 z-20 w-1.5 cursor-col-resize hover:bg-accent/40 ${side === 'left' ? 'right-0' : 'left-0'}`}
    />
  );
}
