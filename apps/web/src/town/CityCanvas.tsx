// The city and the founder on one canvas over the pane (cityGL.ts), drawn again whenever the camera moves, the founder steps or a door
// swings.
import { useLayoutEffect, useRef, useState, useSyncExternalStore } from 'react';
import type { Camera } from '#src/town/camera.tsx';
import { cityGLOf, type CityGL, type CityLook } from '#src/town/cityGL.ts';
import type { Drawn, Town } from '#src/town/cityPicture.ts';
import { DoorSwing, type Way } from '#src/town/door.tsx';
import { useFounderSprite, type Founder, type Ground } from '#src/town/founder.tsx';
import { ratioFor } from '#src/town/gl.ts';

export function CityCanvas({
  town,
  drawn,
  swing,
  scale,
  camera,
  pane: [pw, ph],
  founder,
  ground,
}: {
  town: Town;
  drawn: Drawn;
  /** The door tagged `tag` swinging `way`. */
  swing: { tag: string; way: Way; onDone: () => void } | null;
  scale: number;
  camera: Camera;
  pane: [number, number];
  founder: Founder;
  ground: Ground;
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
  const [ox, oy] = useSyncExternalStore(camera.subscribe, camera.at).split(',').map(Number);
  const { sprite } = useFounderSprite(founder, ground);
  /** The door swinging and how far. */
  const [swung, setSwung] = useState<CityLook['swing']>(null);
  const ratio = ratioFor(pw, ph, window.devicePixelRatio || 1);
  const [cw, ch] = [Math.round(pw * ratio), Math.round(ph * ratio)];
  const placed = Number.isFinite(ox) && Number.isFinite(oy);
  useLayoutEffect(() => {
    gl?.set({
      town,
      view: drawn.view,
      swing: swung,
      o: placed ? [ox, oy] : undefined,
      scale,
      ratio,
      canvas: [cw, ch],
      sprites: sprite ? [sprite] : [],
    });
  }, [gl, town, drawn, swung, placed, ox, oy, scale, ratio, cw, ch, sprite]);
  const swingDoor = (angle: number | null) => setSwung(angle === null || !swing ? null : { tag: swing.tag, angle, out: false });
  return (
    <>
      <canvas key={life} ref={ref} className="pointer-events-none absolute top-0 left-0" style={{ width: pw, height: ph }} />
      {swing && <DoorSwing key={swing.tag} way={swing.way} onAngle={swingDoor} onDone={swing.onDone} />}
    </>
  );
}
