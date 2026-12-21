// The city and the founder on one canvas over the pane (cityGL.ts), drawn again whenever the camera moves or zooms, the founder steps or
// a door swings.
import { useLayoutEffect, useRef, useState } from 'react';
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
}) {
  const ref = useRef<HTMLCanvasElement>(null);
  const [gl, setGl] = useState<CityGL | null>(null);
  // A graphics context the page took away is not given back: a new canvas gets a new one.
  const [life, setLife] = useState(0);
  useLayoutEffect(() => {
    const made = ref.current && cityGLOf(ref.current, () => setLife((n) => n + 1));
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
  useLayoutEffect(() => {
    if (!gl) return;
    const put = () => {
      const [ox, oy] = camera.at().split(',').map(Number);
      const [eye, scale] = [camera.eye() ?? from, camera.scale()];
      const me = founder.get();
      const mine = founderSprite(me, ground, look);
      const { behind, before } = spritesByHq(others, ground, me);
      const sprites = [...behind, ...(mine ? [mine] : []), ...before];
      const o: [number, number] | undefined = Number.isFinite(ox) && Number.isFinite(oy) ? [ox, oy] : undefined;
      gl.set({ o, eye, scale, lean: leanBy([a, b], eye - from, scale), sprites });
    };
    put();
    const offs = [camera.subscribe(put), founder.subscribe(put)];
    return () => offs.forEach((off) => off());
  }, [gl, camera, founder, ground, look, others, from, a, b]);
  const swingDoor = (angle: number | null) => setSwung(angle === null || !swing ? null : { tag: swing.tag, angle, out: false });
  return (
    <>
      <canvas key={life} ref={ref} className="pointer-events-none absolute top-0 left-0" style={{ width: pw, height: ph }} />
      {swing && <DoorSwing key={swing.tag} way={swing.way} onAngle={swingDoor} onDone={swing.onDone} />}
    </>
  );
}
