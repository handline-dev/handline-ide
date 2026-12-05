// The office's canvas (officeGL.ts draws it): the room from where the camera stands now (Aimed), the people pushed onto it (Figures), the
// front wall over them with its door (OfficeDoor). Drawn at the screen's pixels, its own lean on what was placed drawn into it and the
// page's lean on it undone (useLeant), so no step of the way blurs a pixel.
import { createContext, use, useEffect, useLayoutEffect, useRef, useState, type MouseEvent, type ReactNode } from 'react';
import { officeGLOf, type OfficeGL } from '#src/town/officeGL.ts';
import { Aimed, useLeant } from '#src/town/officeView.tsx';
import { useScreens } from '#src/town/monitors.tsx';
import type { Drawn } from '#src/town/office.ts';
import type { Sprite } from '#src/town/cover.ts';
import { DoorSwing, type Way } from '#src/town/door.tsx';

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
  /** The pointer moving over it, leaving it or clicking, at that pixel of the picture as placed. */
  onPoint?: (what: 'move' | 'leave' | 'click', at: [number, number]) => void;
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
  const eye = use(Aimed);
  const { plan } = drawn;
  const { lean, pad, ratio, style } = useLeant(drawn.w * scale, drawn.h * scale);
  const canvas: [number, number] = [Math.round((drawn.w * scale + 2 * pad) * ratio), Math.round(drawn.h * scale * ratio)];
  const [cw, ch] = canvas;
  useLayoutEffect(() => {
    if (eye !== null) gl?.set({ plan, eye });
  }, [gl, plan, eye]);
  useLayoutEffect(() => {
    gl?.set({ scale, ratio, pad, lean, canvas: [cw, ch], shadows: drawn.cast.shadows, seeThrough, wallRows: wallRowsOf(drawn) });
  }, [gl, scale, ratio, pad, lean, cw, ch, drawn, seeThrough]);
  useScreens(gl && ((screens) => gl.set({ screens })), drawn.screens);
  // Where the pointer is on the canvas, unleant, then back through the lean to the picture's pixel as placed.
  const at = (e: MouseEvent<HTMLCanvasElement>): [number, number] => {
    const [x, y] = [e.nativeEvent.offsetX - pad, e.nativeEvent.offsetY];
    return [(x - lean.skew * y - lean.shift) / scale, y / scale];
  };
  return (
    <Office value={gl}>
      <canvas
        key={life}
        ref={ref}
        className="absolute origin-top-left"
        style={style}
        onPointerMove={onPoint && ((e) => onPoint('move', at(e)))}
        onPointerLeave={onPoint && ((e) => onPoint('leave', at(e)))}
        onClick={onPoint && ((e) => onPoint('click', at(e)))}
      />
      {children}
    </Office>
  );
}

/** Rows above the front wall's top a door swung into the room may still reach. */
const DOOR_REACH = 24;

/** The picture rows the front wall takes, from the top of its highest column, with room for its door; null with no wall. */
function wallRowsOf({ front: { top }, h }: Drawn): [number, number] | null {
  const highest = top.reduce((m, t) => Math.min(m, t), h);
  return highest >= h ? null : [Math.max(0, highest - DOOR_REACH), h];
}

/** The people, back to front, drawn into the office's picture. Draws nothing on the page itself. */
export function Figures({ sprites }: { sprites: readonly Sprite[] }) {
  const gl = use(Office);
  useLayoutEffect(() => gl?.set({ sprites }), [gl, sprites]);
  return null;
}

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
