// The people over a drawn room or the city, on one canvas the graphics card draws at the screen's pixels (spriteView.ts), back to front,
// each hidden where the room stands in front of it (cover.ts). It takes no clicks.
import { useLayoutEffect, useReducer, useRef, useState } from 'react';
import type { Cover, Sprite } from '#src/town/cover.ts';
import { spriteViewOf, type SpriteView } from '#src/town/spriteView.ts';
import { useLeant } from '#src/town/officeView.tsx';
import { useFounderSprite, type Founder, type Ground } from '#src/town/founder.tsx';
import type { Box } from '#src/town/people.ts';

/** How far the founder's canvas in the city moves at a time, in picture pixels. */
const STEP = 8;

/** `sprites` over a picture `w` by `h` pixels drawn `scale` times as big, hidden by `cover`; `fresh` changes when `cover`'s canvases are
 *  drawn again in place. With `part` (picture pixels), the canvas takes only that much of the picture: a big one (the city) at the screen's
 *  pixels would take more than a canvas can. */
export function Figures({
  sprites,
  cover,
  fresh,
  w,
  h,
  scale,
  part,
}: {
  sprites: readonly Sprite[];
  cover: Cover | null;
  fresh?: unknown;
  w: number;
  h: number;
  scale: number;
  part?: Box;
}) {
  const ref = useRef<HTMLCanvasElement>(null);
  const [view, setView] = useState<SpriteView | null>(null);
  // A sheet loaded: drawn again.
  const [sheets, loaded] = useReducer((n: number) => n + 1, 0);
  useLayoutEffect(() => {
    const made = ref.current && spriteViewOf(ref.current, loaded);
    setView(made);
    return () => made?.dispose();
  }, []);
  const box = part && { x: part.x * scale, y: part.y * scale, w: part.w * scale, h: part.h * scale };
  const { lean, ratio, style, at, view: shows } = useLeant(w * scale, h * scale, box);
  const [ax, ay, vw, vh] = [...at, ...shows];
  useLayoutEffect(() => view?.cover(cover), [view, cover, fresh]);
  useLayoutEffect(() => {
    if (!view) return;
    const frame = {
      size: [w, h] as [number, number],
      scale,
      ratio,
      lean,
      at: [ax, ay] as [number, number],
      view: [vw, vh] as [number, number],
    };
    let next = 0;
    // A cheer hops frame by frame till it ends.
    const draw = () => {
      if (view.draw(sprites, frame, Date.now())) next = requestAnimationFrame(draw);
    };
    draw();
    return () => cancelAnimationFrame(next);
  }, [view, sprites, cover, fresh, w, h, scale, ratio, lean, ax, ay, vw, vh, sheets]);
  return <canvas ref={ref} className="pointer-events-none absolute origin-top-left" style={style} />;
}

/** The founder alone (the city), hidden as `cover` says. */
export function FounderFigure({
  founder,
  ground,
  ...rest
}: { founder: Founder; ground: Ground } & Omit<Parameters<typeof Figures>[0], 'sprites'>) {
  const { sprite } = useFounderSprite(founder, ground);
  // Round the founder only, a few pixels more each side, in steps so the canvas is seldom made again.
  if (!sprite) return null;
  const part = {
    x: STEP * Math.floor(sprite.box.x / STEP) - STEP,
    y: STEP * Math.floor(sprite.box.y / STEP) - STEP,
    w: STEP * Math.ceil(sprite.box.w / STEP) + 3 * STEP,
    h: STEP * Math.ceil(sprite.box.h / STEP) + 3 * STEP,
  };
  return <Figures sprites={[sprite]} part={part} {...rest} />;
}
