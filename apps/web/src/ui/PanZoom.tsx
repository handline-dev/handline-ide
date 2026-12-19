// A zoomable, pannable view of fixed-size content, as the picture viewer's stage: it opens fitted (never past 100%), the wheel or a
// pinch zooms toward the pointer, a drag pans, and the zoom buttons sit inside it at the bottom right.
import { useGesture } from '@use-gesture/react';
import { useImperativeHandle, useRef, useState, type MouseEvent, type ReactNode } from 'react';
import { useSize } from '#src/ui/useSize.ts';
import { ZoomTools, type ZoomControls } from '#src/viewer/ZoomTools.tsx';

type View = { s: number; x: number; y: number };
const MAX_ZOOM = 4;
const PAD = 24;
/** A drag past this many pixels pans and is not a click on what it started on. */
const SLOP = 4;

export function PanZoom({
  w,
  h,
  height,
  className,
  children,
}: {
  /** The content's own size. */
  w: number;
  h: number;
  /** The view's height. */
  height: number;
  className?: string;
  children: ReactNode;
}) {
  const box = useRef<HTMLDivElement>(null);
  const room = useSize(box, (el) => ({ w: el.clientWidth, h: el.clientHeight }), { w: 0, h: 0 });
  const [view, setView] = useState<View | null>(null);
  const moved = useRef(false);
  const controls = useRef<ZoomControls>(null);
  const fit = room.w > 0 && w > 0 ? Math.min(1, (room.w - PAD * 2) / w, (room.h - PAD * 2) / h) : 1;
  const at: View = view ?? { s: fit, x: (room.w - w * fit) / 2, y: (room.h - h * fit) / 2 };
  const zoomTo = (s: number, px: number, py: number) => {
    const k = Math.min(MAX_ZOOM, Math.max(fit / 2, s));
    setView({ s: k, x: px - (px - at.x) * (k / at.s), y: py - (py - at.y) * (k / at.s) });
  };
  const local = (cx: number, cy: number) => {
    const r = box.current!.getBoundingClientRect();
    return { x: cx - r.left, y: cy - r.top };
  };
  useImperativeHandle(controls, () => ({ fit: () => setView(null), zoomBy: (k) => zoomTo(at.s * k, room.w / 2, room.h / 2) }));
  useGesture(
    {
      onDrag: ({ first, last, delta: [dx, dy], movement: [mx, my] }) => {
        if (first) moved.current = false;
        if (Math.hypot(mx, my) > SLOP) moved.current = true;
        if (moved.current) setView((v) => ({ ...(v ?? at), x: (v ?? at).x + dx, y: (v ?? at).y + dy }));
        // A release outside the box fires no click to swallow: the flag clears after the click would have come.
        if (last) setTimeout(() => (moved.current = false));
      },
      onPinch: ({ origin: [ox, oy], offset: [s] }) => {
        const p = local(ox, oy);
        zoomTo(s, p.x, p.y);
      },
      // A scroll pans; Cmd + wheel zooms. A pinch, and Ctrl + wheel, arrive as onPinch.
      onWheel: ({ event, delta: [dx, dy], pinching }) => {
        if (pinching || event.ctrlKey) return;
        if (event.metaKey) {
          const p = local(event.clientX, event.clientY);
          return zoomTo(at.s * Math.exp(-dy * 0.002), p.x, p.y);
        }
        setView((v) => ({ ...(v ?? at), x: (v ?? at).x - dx, y: (v ?? at).y - dy }));
      },
    },
    {
      target: box,
      eventOptions: { passive: false },
      drag: { pointer: { buttons: [1] } },
      pinch: { from: () => [at.s, 0], scaleBounds: { min: fit / 2, max: MAX_ZOOM }, rubberband: false },
      wheel: { preventDefault: true },
    },
  );
  // A drag that panned does not also click the card it began on.
  const swallow = (e: MouseEvent) => {
    if (!moved.current) return;
    e.stopPropagation();
    e.preventDefault();
    moved.current = false;
  };
  return (
    <div
      ref={box}
      onClickCapture={swallow}
      style={{ height }}
      className={`relative touch-none overflow-hidden select-none ${className ?? ''}`}
    >
      <div
        className={`absolute top-0 left-0 origin-top-left ${room.w ? '' : 'invisible'}`}
        style={{ width: w, height: h, transform: `translate(${at.x}px, ${at.y}px) scale(${at.s})` }}
      >
        {children}
      </div>
      <div className="absolute right-2 bottom-2 flex items-center gap-0.5 rounded-md border border-border bg-bg p-0.5">
        <ZoomTools zoom={at.s} controls={controls} />
      </div>
    </div>
  );
}
