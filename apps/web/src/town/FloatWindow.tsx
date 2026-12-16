// A window floating over the town (Windows.tsx) in its place at the left or the right, the town's height less a gap above and below:
// its inner edge drags its width, and folded it is a strip of its tabs' icons that opens it again.
import { animate, motion, useMotionValue, type MotionValue } from 'framer-motion';
import { useLayoutEffect, useRef, type PointerEvent } from 'react';
import { Workspace, type Grip, type Dispatch, type IconFor } from '#src/Workspace.tsx';
import { iconOf } from '#src/layout/kinds.tsx';
import { holds, panes, type Tab } from '#src/layout/tree.ts';
import { isWebTab, WebTabIcon } from '#src/layout/webTabsHere.tsx';
import { GAP, type Side, type Win } from '#src/town/windows.ts';

export function FloatWindow({
  win,
  side,
  wide,
  least,
  most,
  folded,
  focus,
  onFocus,
  dispatch,
  reopen,
  iconFor,
  grip,
  onUnfold,
  onWidth,
}: {
  win: Win;
  side: Side;
  /** Its width as drawn, in px, and the least and most its edge is dragged to. */
  wide: number;
  least: number;
  most: number;
  /** Drawn as a strip: its tabs are kept as they are, not drawn, so a web page in it hides too (tools/webPages.tsx). */
  folded: boolean;
  focus: string;
  onFocus: (pane: string) => void;
  dispatch: Dispatch;
  /** Opens the town's last close again. */
  reopen: () => void;
  iconFor: IconFor;
  grip: Grip;
  onUnfold: () => void;
  onWidth: (w: number) => void;
}) {
  // While its edge is dragged it follows the pointer by this, which draws without rendering the tabs again.
  const width = useMotionValue(wide);
  useLayoutEffect(() => {
    const glide = animate(width, wide, { duration: 0.2, ease: 'easeOut' });
    return () => glide.stop();
  }, [wide, width]);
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
      className={`absolute flex overflow-hidden rounded-md border border-border bg-bg shadow-xl z-20 ${away ? 'unfocused' : ''}`}
    >
      <div
        className={folded ? `invisible absolute inset-y-0 flex ${side === 'left' ? 'left-0' : 'right-0'}` : 'flex min-w-0 flex-1'}
        style={folded ? { width: win.w } : undefined}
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
      </div>
      {folded ? (
        <Strip tabs={panes(win.root).flatMap((p) => p.tabs)} side={side} iconFor={iconFor} onOpen={onUnfold} />
      ) : (
        <Edge side={side} width={width} least={least} most={most} onDone={onWidth} />
      )}
    </motion.div>
  );
}

/** A folded window: its tabs' icons down a strip, one button that opens it again. */
function Strip({ tabs, side, iconFor, onOpen }: { tabs: Tab[]; side: Side; iconFor: IconFor; onOpen: () => void }) {
  const icon = (t: Tab) => iconFor(t.opens) ?? (isWebTab(t.opens) ? <WebTabIcon tab={t.id} base={iconOf(t.opens)} /> : iconOf(t.opens));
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
  onDone,
}: {
  side: Side;
  width: MotionValue<number>;
  least: number;
  most: number;
  onDone: (w: number) => void;
}) {
  const from = useRef<{ x: number; w: number } | null>(null);
  const drag = (e: PointerEvent) => {
    const s = from.current;
    if (!s) return;
    const d = e.clientX - s.x;
    const asked = Math.max(Math.min(least, s.w), side === 'left' ? s.w + d : s.w - d);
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
    const s = from.current;
    if (!s) return;
    from.current = null;
    document.body.style.cursor = '';
    if (width.get() !== s.w) onDone(width.get()); // a press alone leaves a filled window filled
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
