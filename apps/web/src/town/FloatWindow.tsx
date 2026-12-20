// A window floating over the town (Windows.tsx) in its place at the left or the right, the town's height less a gap above and below:
// its inner edge drags its width, folded it is a strip of its tabs' icons that opens it again, and hidden it is slid out past its side
// with its edge in view, one button that brings it back. Swapped to the other side, it slides across.
import { animate, motion, useMotionValue, useReducedMotion, useTransform, type MotionValue } from 'framer-motion';
import { useEffect, useEffectEvent, useLayoutEffect, useRef, useState, type PointerEvent } from 'react';
import { Workspace, type Grip, type Dispatch, type IconFor } from '#src/Workspace.tsx';
import { iconOf } from '#src/layout/kinds.tsx';
import { holds, panes, type Tab } from '#src/layout/tree.ts';
import { EDGE, GAP, type Side, type Win } from '#src/town/windows.ts';
import { CARRIED } from '#src/layout/paneGrip.tsx';
import { holdEdge } from '#src/ui/dragThrough.ts';
import { LeavesWhole } from '#src/ui/Grow.tsx';
import type { Shift } from '#src/town/carryWindow.ts';

/** How far a closed window sits off its place toward its side, and how blurred, in px. */
const [SHUT_BY, SHUT_BLUR] = [36, 12];
/** How far past its side a window slid away goes, its shadow out of view too, in px. */
const AWAY_BY = 48;
/** Open: no blur left at the end, as a filter would place its fixed children (the Quote button) by the window, not the viewport. */
const OPEN = { opacity: 1, x: 0, filter: 'blur(0px)', transitionEnd: { filter: 'none' } };

export function FloatWindow({
  win,
  side,
  town,
  lifted,
  carried,
  shift,
  wide,
  least,
  most,
  folded,
  slidOut,
  focus,
  onFocus,
  dispatch,
  reopen,
  iconFor,
  grip,
  onUnfold,
  onUnhide,
  onWidth,
  onDrag,
  onDragOff,
  cap,
}: {
  win: Win;
  side: Side;
  /** The town's width, in px. */
  town: number;
  /** The window carried in the last swap: it slides over the other. */
  lifted: boolean;
  /** Its grip carries it now: it takes no drop, what is under it does. */
  carried: boolean;
  /** How far it is moved from its place, carried or gliding back from being let go; null: it is not. */
  shift: Shift | null;
  /** Its width as drawn, in px, and the least and most its edge is dragged to. */
  wide: number;
  least: number;
  most: number;
  /** Drawn as a strip: its tabs are kept as they are, not drawn, so a web page in it hides too (tools/webPages.tsx). */
  folded: boolean;
  /** Slid all the way out past its side, kept as it is till it comes back. */
  slidOut: boolean;
  focus: string;
  onFocus: (pane: string) => void;
  dispatch: Dispatch;
  /** Opens the town's last close again. */
  reopen: () => void;
  iconFor: IconFor;
  grip: Grip;
  onUnfold: () => void;
  onUnhide: () => void;
  onWidth: (w: number) => void;
  /** Its edge has it this wide now, before it is let go. */
  onDrag: (w: number) => void;
  /** Its edge let go with its width as it was, or gone mid-drag. */
  onDragOff: () => void;
  /** The most it is drawn at while the other window's edge pushes it. */
  cap: MotionValue<number>;
}) {
  // While its edge is dragged it follows the pointer by this, which draws without rendering the tabs again.
  const width = useMotionValue(wide);
  useLayoutEffect(() => {
    // Pushed to its new width, it is drawn there already: it does not glide back out first.
    if (cap.get() < width.get()) width.set(cap.get());
    cap.set(Infinity);
    const glide = animate(width, wide, { duration: 0.2, ease: 'easeOut' });
    return () => glide.stop();
  }, [wide, width, cap]);
  const drawn = useTransform(() => Math.min(width.get(), cap.get()));
  const hidden = !!win.hidden;
  const { offset, veiled } = useSlide({ side, town, wide, width, hidden, slidOut });
  // Moved by left and top, not a transform: a fixed child (the Quote button) stays placed by the viewport.
  const across = useTransform(() => offset.get() + (side === 'left' ? 1 : -1) * (shift?.x.get() ?? 0));
  const down = useTransform(() => GAP + (shift?.y.get() ?? 0));
  const up = useTransform(() => GAP - (shift?.y.get() ?? 0));
  const mine = holds(win.root, focus);
  // The other window has the keys: this one draws in the unfocused colours, as a pane beside the focused one does.
  const away = !!focus && !mine;
  const still = useReducedMotion();
  // Opening, it comes in a little from its side out of a blur; closing, it goes back the same way, easing in so the start shows.
  const shut = still ? { opacity: 0 } : { opacity: 0, x: (side === 'left' ? -1 : 1) * SHUT_BY, filter: `blur(${SHUT_BLUR}px)` };
  return (
    <motion.div
      data-no-walk
      {...(carried ? { [CARRIED]: '' } : {})}
      initial={shut}
      animate={OPEN}
      exit={{ ...shut, transition: { duration: 0.3, ease: [0.4, 0, 0.6, 1] } }}
      transition={{ duration: 0.32, ease: [0.2, 0.8, 0.2, 1] }}
      onPointerDownCapture={() => onFocus(focus && mine ? focus : panes(win.root)[0].id)}
      // A layer of its own, which the town moving under it does not paint again. By opacity, not transform: a fixed child (the Quote button)
      // stays placed by the viewport, but while it opens or closes.
      // Both sides named: swapped, it is placed from the other one, and a side left out would keep its old value.
      style={{
        left: side === 'left' ? across : 'auto',
        right: side === 'right' ? across : 'auto',
        width: drawn,
        top: down,
        bottom: up,
        willChange: 'opacity',
      }}
      className={`absolute flex ${lifted ? 'z-30' : 'z-20'} ${away ? 'unfocused' : ''}`}
    >
      <div inert={slidOut} className="relative flex min-w-0 flex-1 overflow-hidden rounded-md border border-border bg-bg shadow-xl">
        <div
          inert={hidden}
          className={
            folded
              ? `invisible absolute inset-y-0 flex ${side === 'left' ? 'left-0' : 'right-0'}`
              : // A web page is laid over the app, not cut by the town's edge: out of sight, it is hidden and goes on working.
                `flex min-w-0 flex-1 ${veiled ? '[&_[data-web-slot]]:invisible' : ''}`
          }
          style={folded ? { width: win.w } : undefined}
        >
          <LeavesWhole>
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
          </LeavesWhole>
        </div>
        {hidden ? (
          <button
            type="button"
            aria-label={`Show the ${side} window`}
            title={panes(win.root)
              .flatMap((p) => p.tabs.map((t) => t.title))
              .join('\n')}
            onClick={onUnhide}
            className="absolute inset-0 z-30 cursor-pointer outline-none hover:bg-hover/40 focus-visible:ring-2 focus-visible:ring-accent focus-visible:ring-inset"
          />
        ) : folded ? (
          <Strip tabs={panes(win.root).flatMap((p) => p.tabs)} side={side} iconFor={iconFor} onOpen={onUnfold} />
        ) : null}
      </div>
      {hidden || folded || slidOut ? null : (
        <Edge side={side} width={width} least={least} most={most} onDrag={onDrag} onOff={onDragOff} onDone={onWidth} />
      )}
    </motion.div>
  );
}

/** How far the window is from its side of the town `town` px wide: GAP, EDGE px in view when hidden, out of view when `slidOut`. Moved to
 *  the other side, it starts where it was (`width`: as wide as it is drawn now) and slides there; with reduced motion it is there at once.
 *  `veiled`: it is out of view or sliding back, so its web pages, laid over the app and not cut by the town's edge, stay hidden. */
function useSlide({
  side,
  town,
  wide,
  width,
  hidden,
  slidOut,
}: {
  side: Side;
  town: number;
  wide: number;
  width: MotionValue<number>;
  hidden: boolean;
  slidOut: boolean;
}) {
  const to = slidOut ? -wide - AWAY_BY : hidden ? EDGE - wide : GAP;
  const offset = useMotionValue(to);
  const [out, setOut] = useState(hidden || slidOut);
  const was = useRef(side);
  const still = useReducedMotion();
  useLayoutEffect(() => {
    if (was.current !== side) offset.set(town - width.get() - offset.get());
    was.current = side;
    const glide = animate(offset, to, still ? { duration: 0 } : { duration: 0.2, ease: 'easeOut' });
    void glide.then(() => setOut(hidden || slidOut));
    return () => glide.stop();
  }, [side, to, town, width, hidden, slidOut, still, offset]);
  return { offset, veiled: hidden || slidOut || out };
}

/** A folded window: its tabs' icons down a strip, one button that opens it again. */
function Strip({ tabs, side, iconFor, onOpen }: { tabs: Tab[]; side: Side; iconFor: IconFor; onOpen: () => void }) {
  const icon = (t: Tab) => iconFor(t.opens) ?? iconOf(t.opens);
  return (
    <button
      type="button"
      aria-label={`Open the ${side} window`}
      title={tabs.map((t) => t.title).join('\n')}
      onClick={onOpen}
      className="flex min-w-0 flex-1 flex-col items-center gap-4 overflow-hidden py-3 text-muted outline-none hover:bg-hover focus-visible:ring-2 focus-visible:ring-accent focus-visible:ring-inset"
    >
      {tabs.map((t) => (
        <span key={t.id} className="flex shrink-0">
          {icon(t)}
        </span>
      ))}
    </button>
  );
}

/** A window's inner edge, dragged to widen or narrow it up to `most` px. */
function Edge({
  side,
  width,
  least,
  most,
  onDrag,
  onOff,
  onDone,
}: {
  side: Side;
  width: MotionValue<number>;
  least: number;
  most: number;
  onDrag: (w: number) => void;
  onOff: () => void;
  onDone: (w: number) => void;
}) {
  const from = useRef<{ x: number; w: number; letGo: () => void } | null>(null);
  const [held, setHeld] = useState(false);
  // Pages let the pointer through from when it comes over the edge: one let through only at the press still takes a quick first move.
  const over = useRef(false);
  const gone = useEffectEvent(() => {
    if (from.current || over.current) holdEdge(false);
    if (!from.current) return;
    removeEventListener('blur', from.current.letGo);
    document.body.style.cursor = '';
    onOff();
  });
  useEffect(() => () => gone(), []);
  const drag = (e: PointerEvent) => {
    const s = from.current;
    if (!s) return;
    if (!e.buttons) return s.letGo(); // let go where no release reached the app (over a page)
    const d = e.clientX - s.x;
    const asked = Math.max(Math.min(least, s.w), side === 'left' ? s.w + d : s.w - d);
    width.set(Math.min(most, asked));
    onDrag(width.get());
  };
  const endResize = () => {
    const s = from.current;
    if (!s) return;
    from.current = null;
    removeEventListener('blur', s.letGo);
    holdEdge(over.current);
    setHeld(false);
    document.body.style.cursor = '';
    if (width.get() !== s.w)
      onDone(width.get()); // a press alone leaves a filled window filled
    else onOff();
  };
  const startResize = (e: PointerEvent<HTMLDivElement>) => {
    e.preventDefault();
    e.stopPropagation();
    const el = e.currentTarget;
    const id = e.pointerId;
    el.setPointerCapture(id);
    // The app losing focus mid-drag (a switch to another app) ends the drag where it is.
    const letGo = () => {
      endResize();
      if (el.hasPointerCapture(id)) el.releasePointerCapture(id);
    };
    addEventListener('blur', letGo);
    from.current = { x: e.clientX, w: width.get(), letGo };
    holdEdge(true);
    setHeld(true);
    document.body.style.cursor = 'col-resize';
  };
  const enter = () => {
    over.current = true;
    holdEdge(true);
  };
  const leave = () => {
    over.current = false;
    if (!from.current) holdEdge(false);
  };
  // Straddles the window's border, mostly outside it: inside, a web page laid over the window would take the press.
  return (
    <div
      aria-hidden
      onPointerDown={startResize}
      onPointerMove={drag}
      onLostPointerCapture={endResize}
      onPointerEnter={enter}
      onPointerLeave={leave}
      data-held={held || undefined}
      className={`group absolute inset-y-0 z-20 w-2 cursor-col-resize ${side === 'left' ? '-right-1.25' : '-left-1.25'}`}
    >
      <span
        className={`pointer-events-none absolute inset-y-1.5 w-0.5 rounded-full bg-accent opacity-0 transition-opacity group-hover:opacity-100 group-data-held:opacity-100 ${side === 'left' ? 'right-1' : 'left-1'}`}
      />
    </div>
  );
}
