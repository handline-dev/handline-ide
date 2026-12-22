// The office's canvas (officeGL.ts draws it): the room from where the camera stands now (Followed.tsx), the people pushed onto it (Cast.tsx People), the
// front wall over them with its door (OfficeDoor). Drawn at the screen's pixels over what the pane shows, its own lean on what was placed
// drawn into it and the page's lean on it undone (leantOf), so no step of the way blurs a pixel.
import {
  createContext,
  use,
  useEffect,
  useEffectEvent,
  useLayoutEffect,
  useRef,
  useState,
  type MouseEvent,
  type PointerEvent,
  type ReactNode,
} from 'react';
import { officeGLOf, type OfficeGL } from '#src/town/officeGL.ts';
import { PICK_AT } from '#src/town/pieceContext.ts';
import { leantOf } from '#src/town/officeView.tsx';
import { RoomPlacing } from '#src/town/Followed.tsx';
import { useScreens } from '#src/town/monitors.tsx';
import type { Off } from '#src/town/laid.ts';
import type { Drawn } from '#src/town/office.ts';
import { DoorSwing, type Way } from '#src/town/door.tsx';
import { useNewest, useOfficeNow } from '#src/town/spots.ts';
import { useEvening } from '#src/town/daylight.ts';

/** The office's drawing, for what is drawn into it. */
const Office = createContext<OfficeGL | null>(null);

/** `drawn`'s room drawn `scale` times as big, the front wall going see-through while someone reaches into it (`seeThrough`); `children`
 *  draw into it or over it. */
export function OfficePicture({
  drawn,
  scale,
  seeThrough,
  off,
  onPoint,
  onPress,
  onSecondary,
  onShown,
  children,
}: {
  drawn: Drawn;
  scale: number;
  seeThrough: boolean;
  /** The pieces that stand elsewhere than `drawn` has them. */
  off: Off;
  /** The pointer moving over it or clicking, at that pixel of the picture as placed, or leaving it; a click, with the piece under it. */
  onPoint?: (what: 'move' | 'leave' | 'click', at?: [number, number], piece?: string | null) => void;
  /** Instead, while the office is arranged: the pointer pressed, moved, let go or lost, at that pixel (null off the picture); pressed,
   *  with the kept layout's piece under it (null none). */
  onPress?: (what: 'down' | 'move' | 'up' | 'cancel', at: [number, number] | null, piece: string | null) => void;
  /** A right-click, or a click with Control, is pressed: the piece under it (null none), before the context menu opens. */
  onSecondary?: (piece: string | null) => void;
  /** The room is first drawn on the canvas. */
  onShown?: () => void;
  children: ReactNode;
}) {
  const ref = useRef<HTMLCanvasElement>(null);
  const [gl, setGl] = useState<OfficeGL | null>(null);
  // A graphics context the page took away is not given back: a new canvas gets a new one.
  const [life, setLife] = useState(0);
  const shown = useEffectEvent(() => onShown?.());
  useLayoutEffect(() => {
    const made = ref.current && officeGLOf(ref.current, { lost: () => setLife((n) => n + 1), shown });
    setGl(made);
    return () => made?.dispose();
  }, [life]);
  const placing = use(RoomPlacing);
  const { plan } = drawn;
  const [w, h] = [drawn.w * scale, drawn.h * scale];
  // Each step of the walk leans the room on: the canvas follows it here, outside React renders, in the same frame as the room moves.
  useLayoutEffect(() => {
    const el = ref.current;
    if (!gl || !el || !placing) return;
    const put = () => {
      const p = placing.get();
      if (!p) return;
      const { origin, ratio, style, canvas } = leantOf(p, w, h);
      Object.assign(el.style, style);
      gl.set({ plan, eye: p.eye, lean: p.lean, origin, ratio, canvas, scale });
    };
    put();
    return placing.subscribe(put);
  }, [gl, placing, plan, w, h, scale]);
  useLayoutEffect(() => gl?.set({ off }), [gl, off]);
  const evening = useEvening();
  useLayoutEffect(() => gl?.set({ evening }), [gl, evening]);
  // From the newest drawing: passing a place renders nothing.
  const office = useOfficeNow();
  useNewest(office, (d) => gl?.set({ seeThrough, wallRows: wallRowsOf(d) }));
  useScreens(gl && ((screens) => gl.set({ screens })), drawn.screens, {
    now: () => office?.shown()?.screens ?? drawn.screens,
    follow: office?.subscribe,
  });
  // Where the pointer is on the canvas, unleant, then back through the lean to the picture's pixel as placed; null off the picture, which
  // the canvas covers past its edges where the pane does.
  const at = (e: MouseEvent<HTMLCanvasElement>): [number, number] | null => {
    const p = placing?.get();
    if (!p) return null;
    const { origin } = leantOf(p, w, h);
    const [x, y] = [e.nativeEvent.offsetX + origin[0], e.nativeEvent.offsetY + origin[1]];
    const [px, py] = [(x - p.lean.skew * y - p.lean.shift) / scale, y / scale];
    return px >= 0 && py >= 0 && px < drawn.w && py < drawn.h ? [px, py] : null;
  };
  const point = (what: 'move' | 'click', e: MouseEvent<HTMLCanvasElement>) => {
    const p = at(e);
    if (p) onPoint?.(what, p, what === 'click' ? pieceUnder(e) : null);
    else if (what === 'move') onPoint?.('leave');
  };
  const secondary = (e: PointerEvent<HTMLCanvasElement>) => e.button === 2 || (e.button === 0 && e.ctrlKey);
  const press = (what: 'down' | 'move' | 'up' | 'cancel', e: PointerEvent<HTMLCanvasElement>) => {
    if (what === 'down' && secondary(e)) return onSecondary?.(pieceUnder(e));
    // Pressed, the canvas keeps the pointer till it is let go, so a drag goes on past the picture's edge.
    if (what === 'down') e.currentTarget.setPointerCapture(e.pointerId);
    onPress?.(what, at(e), what === 'down' ? pieceUnder(e) : null);
  };
  /** The piece drawn under the pointer, read from the room as the canvas shows it now: unleant, at the camera's own place. */
  const pieceAtOffset = (offsetX: number, offsetY: number) => {
    const p = placing?.get();
    if (!p || !gl) return null;
    const { origin } = leantOf(p, w, h);
    return gl.pieceAt((offsetX + origin[0]) / scale, (offsetY + origin[1]) / scale);
  };
  const pieceUnder = (e: MouseEvent<HTMLCanvasElement>) => pieceAtOffset(e.nativeEvent.offsetX, e.nativeEvent.offsetY);
  // Something laid over the picture got the press (see PieceMenu.tsx): its client point is taken back through the canvas's skew and scale.
  const pickedFrom = useEffectEvent((e: Event) => {
    const el = ref.current;
    if (!el) return;
    const { clientX, clientY } = (e as CustomEvent<{ clientX: number; clientY: number }>).detail;
    const box = el.getBoundingClientRect();
    const [height, skew] = [parseFloat(el.style.height), -new DOMMatrix(getComputedStyle(el).transform).c];
    const ratio = box.height / height;
    const y = (clientY - box.top) / ratio;
    const x = (clientX - (box.left - ratio * Math.min(0, -skew * height))) / ratio + skew * y;
    onSecondary?.(pieceAtOffset(x, y));
  });
  useEffect(() => {
    const el = ref.current;
    el?.addEventListener(PICK_AT, pickedFrom);
    return () => el?.removeEventListener(PICK_AT, pickedFrom);
  }, [life]);
  const handlers = onPress
    ? {
        onPointerDown: (e: PointerEvent<HTMLCanvasElement>) => press('down', e),
        onPointerMove: (e: PointerEvent<HTMLCanvasElement>) => press('move', e),
        onPointerUp: (e: PointerEvent<HTMLCanvasElement>) => press('up', e),
        onPointerCancel: (e: PointerEvent<HTMLCanvasElement>) => press('cancel', e),
      }
    : {
        onPointerDown: onSecondary && ((e: PointerEvent<HTMLCanvasElement>) => secondary(e) && onSecondary(pieceUnder(e))),
        onPointerMove: onPoint && ((e: PointerEvent<HTMLCanvasElement>) => point('move', e)),
        onPointerLeave: onPoint && (() => onPoint('leave')),
        onClick: onPoint && ((e: MouseEvent<HTMLCanvasElement>) => point('click', e)),
      };
  return (
    <Office value={gl}>
      <canvas key={life} ref={ref} data-office className="absolute origin-top-left" style={PIXELATED} {...handlers} />
      {children}
    </Office>
  );
}

/** The canvas's own pixels kept sharp; where it sits is the placing's (leantOf). */
const PIXELATED = { imageRendering: 'pixelated' } as const;

/** Rows above the front wall's top a door swung into the room may still reach. */
const DOOR_REACH = 24;

/** The picture rows the front wall takes, from the top of its highest column, with room for its door; null with no wall. */
export function wallRowsOf({ front: { top }, h }: Drawn): [number, number] | null {
  const highest = top.reduce((m, t) => Math.min(m, t), h);
  return highest >= h ? null : [Math.max(0, highest - DOOR_REACH), h];
}

/** The office's drawing, for what is drawn into it; null before it is made. */
export const useOfficeGL = () => use(Office);

/** The front wall's door swinging `swing.way`, toward the viewer when `out`, drawn into the office's picture; `onDone` hears a swing end. */
export function OfficeDoor({ swing, onDone }: { swing: { way: Way; out?: boolean } | null; onDone: () => void }) {
  const gl = use(Office);
  const out = !!swing?.out;
  // Shut when the office goes.
  useEffect(() => () => gl?.set({ swing: null }), [gl]);
  if (!gl || !swing) return null;
  return (
    <DoorSwing way={swing.way} on={gl} onAngle={(angle) => gl.set({ swing: angle === null ? null : { angle, out } })} onDone={onDone} />
  );
}
