// The office's canvas (officeGL.ts draws it): the room from where the camera stands now (Followed.tsx), the people pushed onto it (Cast.tsx People), the
// front wall over them with its door (OfficeDoor). Drawn at the screen's pixels over what the pane shows, its own lean on what was placed
// drawn into it and the page's lean on it undone (leantOf), so no step of the way blurs a pixel.
import { createContext, use, useEffect, useLayoutEffect, useRef, useState, type MouseEvent, type ReactNode } from 'react';
import { officeGLOf, type OfficeGL } from '#src/town/officeGL.ts';
import { leantOf } from '#src/town/officeView.tsx';
import { RoomPlacing } from '#src/town/Followed.tsx';
import { useScreens } from '#src/town/monitors.tsx';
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
  onPoint,
  children,
}: {
  drawn: Drawn;
  scale: number;
  seeThrough: boolean;
  /** The pointer moving over it or clicking, at that pixel of the picture as placed, or leaving it. */
  onPoint?: (what: 'move' | 'leave' | 'click', at?: [number, number]) => void;
  children: ReactNode;
}) {
  const ref = useRef<HTMLCanvasElement>(null);
  const [gl, setGl] = useState<OfficeGL | null>(null);
  // A graphics context the page took away is not given back: a new canvas gets a new one.
  const [life, setLife] = useState(0);
  useLayoutEffect(() => {
    const made = ref.current && officeGLOf(ref.current, () => setLife((n) => n + 1));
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
  const evening = useEvening();
  useLayoutEffect(() => gl?.set({ evening }), [gl, evening]);
  // From the newest drawing: passing a place renders nothing.
  const office = useOfficeNow();
  useNewest(office, (d) => gl?.set({ shadows: d.cast.shadows, seeThrough, wallRows: wallRowsOf(d) }));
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
    if (p) onPoint?.(what, p);
    else if (what === 'move') onPoint?.('leave');
  };
  return (
    <Office value={gl}>
      <canvas
        key={life}
        ref={ref}
        className="absolute origin-top-left"
        style={PIXELATED}
        onPointerMove={onPoint && ((e) => point('move', e))}
        onPointerLeave={onPoint && (() => onPoint('leave'))}
        onClick={onPoint && ((e) => point('click', e))}
      />
      {children}
    </Office>
  );
}

/** The canvas's own pixels kept sharp; where it sits is the placing's (leantOf). */
const PIXELATED = { imageRendering: 'pixelated' } as const;

/** Rows above the front wall's top a door swung into the room may still reach. */
const DOOR_REACH = 24;

/** The picture rows the front wall takes, from the top of its highest column, with room for its door; null with no wall. */
function wallRowsOf({ front: { top }, h }: Drawn): [number, number] | null {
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
