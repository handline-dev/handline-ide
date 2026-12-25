// The city and the founder on one canvas over the pane (cityGL.ts), drawn again whenever the camera moves or zooms, the founder steps or
// a door swings.
import { useEffectEvent, useLayoutEffect, useRef, useState } from 'react';
import { aboveOf, riseAt, RISE_MS, type Rise } from '#src/town/cityAbove.ts';
import type { Camera } from '#src/town/camera.tsx';
import { cityGLOf, type CityGL, type CityLook } from '#src/town/cityGL.ts';
import type { Drawn, Town } from '#src/town/cityPicture.ts';
import { DoorSwing, type Way } from '#src/town/door.tsx';
import { founderSprite, type Founder, type Ground } from '#src/town/founder.tsx';
import { useLook } from '#src/town/look.ts';
import { spritesByHq, type StandsByHq } from '#src/town/others.ts';
import { useEvening } from '#src/town/daylight.ts';
import { ratioFor } from '#src/town/gl.ts';
import { leanBy } from '#src/town/pan.ts';

export function CityCanvas({
  town,
  drawn,
  swing,
  camera,
  pane: [pw, ph],
  founder,
  ground,
  others,
  above,
  onAbove,
  onShown,
}: {
  town: Town;
  drawn: Drawn;
  /** The door tagged `tag` swinging `way`. */
  swing: { tag: string; way: Way; onDone: () => void } | null;
  camera: Camera;
  pane: [number, number];
  founder: Founder;
  ground: Ground;
  /** The other people standing by the HQ. */
  others: readonly StandsByHq[];
  /** The camera is up over the city (it is being arranged): it rises when this turns on, comes down when it turns off. */
  above: boolean;
  /** The camera is all the way up and still, with where the picture sits; null while it is not. */
  onAbove: (up: Rise | null) => void;
  /** The first picture of the city is on the canvas. */
  onShown: () => void;
}) {
  const ref = useRef<HTMLCanvasElement>(null);
  const shown = useEffectEvent(() => onShown());
  const [gl, setGl] = useState<CityGL | null>(null);
  // A graphics context the page took away is not given back: a new canvas gets a new one.
  const [life, setLife] = useState(0);
  useLayoutEffect(() => {
    const made = ref.current && cityGLOf(ref.current, () => setLife((n) => n + 1), shown);
    setGl(made);
    return () => made?.dispose();
  }, [life]);
  const look = useLook();
  /** The door swinging and how far. */
  const [swung, setSwung] = useState<CityLook['swing']>(null);
  const ratio = ratioFor(pw, ph, window.devicePixelRatio || 1);
  const [cw, ch] = [Math.round(pw * ratio), Math.round(ph * ratio)];
  const evening = useEvening();
  useLayoutEffect(() => {
    gl?.set({ town, swing: swung, ratio, canvas: [cw, ch], evening });
  }, [gl, town, swung, ratio, cw, ch, evening]);
  // Each step of the founder and of the camera, and each turn of the wheel, is drawn outside React renders, in the frame it was taken; the
  // founder is placed from where `drawn` was, leaning to where the camera stands.
  const [from, a, b] = [drawn.eye, ...drawn.view.side];
  // How far up the camera is, 0 to 1, and the way it is going.
  const rise = useRef({ t: 0, goal: 0, at: 0, frame: 0 });
  const putRef = useRef<(() => void) | null>(null);
  const top = useRef<Rise | null>(null);
  const told = useEffectEvent((up: Rise | null) => onAbove(up));
  useLayoutEffect(() => {
    if (!gl) return;
    const put = () => {
      if (rise.current.t > 0) return;
      const [ox, oy] = camera.at().split(',').map(Number);
      const [eye, scale] = [camera.eye() ?? from, camera.scale()];
      const me = founder.get();
      const mine = founderSprite(me, ground, look);
      const { behind, before } = spritesByHq(others, ground, me);
      const sprites = [...behind, ...(mine ? [mine] : []), ...before];
      const o: [number, number] | undefined = Number.isFinite(ox) && Number.isFinite(oy) ? [ox, oy] : undefined;
      gl.set({ o, eye, scale, lean: leanBy([a, b], eye - from, scale), sprites });
    };
    putRef.current = put;
    put();
    const offs = [camera.subscribe(put), founder.subscribe(put)];
    return () => offs.forEach((off) => off());
  }, [gl, camera, founder, ground, look, others, from, a, b]);
  // The camera rising over the city, or coming back down, a frame at a time, the city's people left out.
  useLayoutEffect(() => {
    if (!gl) return;
    const r = rise.current;
    r.goal = above ? 1 : 0;
    if (above) top.current = aboveOf(town.room, [pw, ph]);
    else told(null);
    if (!above && r.t === 0) return;
    const [ox, oy] = camera.at().split(',').map(Number);
    const stand = { o: [ox, oy] as [number, number], scale: camera.scale(), eye: camera.eye() ?? from };
    const step = (now: number) => {
      r.frame = 0;
      const dt = r.at ? now - r.at : 0;
      r.at = now;
      r.t = Math.max(0, Math.min(1, r.t + ((r.goal ? 1 : -1) * dt) / RISE_MS));
      if (r.t === 0 && !above) {
        // Home again: the camera's own picture takes over.
        r.at = 0;
        gl.set({ pitch: undefined });
        putRef.current?.();
        return;
      }
      const up = riseAt({ room: town.room, from: stand, above: top.current!, t: r.t });
      gl.set({ o: up.o, eye: up.eye, scale: up.scale, pitch: up.pitch, lean: { skew: 0, shift: 0 }, sprites: [] });
      if (r.t === r.goal) {
        r.at = 0;
        if (above) told(up);
        return;
      }
      r.frame = requestAnimationFrame(step);
    };
    cancelAnimationFrame(r.frame);
    r.at = 0;
    r.frame = requestAnimationFrame(step);
    return () => cancelAnimationFrame(r.frame);
  }, [gl, above, town, pw, ph, camera, from]);
  const swingDoor = (angle: number | null) => setSwung(angle === null || !swing ? null : { tag: swing.tag, angle, out: false });
  return (
    <>
      <canvas key={life} ref={ref} className="pointer-events-none absolute top-0 left-0" style={{ width: pw, height: ph }} />
      {swing && <DoorSwing key={swing.tag} way={swing.way} onAngle={swingDoor} onDone={swing.onDone} />}
    </>
  );
}
