// The city's picture, drawn live (live.ts) again whenever the camera moves, and read back round the founder and a swinging door before
// what is drawn over them looks at those pixels.
import { useLayoutEffect, useRef } from 'react';
import type { Drawn, Town } from '#src/town/cityPicture.ts';
import { founderBox, useFounder, type Founder } from '#src/town/founder.tsx';
import { liveOf, rendererOf, type Live } from '#src/town/live.ts';
import type { Box } from '#src/town/people.ts';

/** Pixels read back past the founder's own box. */
const ROUND = 3;

export function CityCanvas({
  town,
  drawn,
  founder,
  door,
  scale,
}: {
  town: Town;
  drawn: Drawn;
  founder: Founder;
  door: Box | null;
  scale: number;
}) {
  const canvas = useRef<HTMLCanvasElement>(null);
  const live = useRef<Live | null>(null);
  useLayoutEffect(() => {
    if (!canvas.current) return;
    const renderer = rendererOf(town.frame.w, town.frame.h, canvas.current);
    const made = liveOf(renderer, town.room, town.frame, true);
    live.current = made;
    return () => {
      made.dispose();
      renderer.dispose();
      live.current = null;
    };
  }, [town]);
  useLayoutEffect(() => live.current?.draw(drawn.view), [town, drawn]);
  // Layout effects run in the tree's order, so these are read before the founder's own drawing (walking.tsx) looks at them.
  const mine = useFounder(founder, (me) => {
    if (!me) return null;
    const b = founderBox(drawn.ground, me.at);
    return [b.x - ROUND, b.y - ROUND, b.w + 2 * ROUND, b.h + 2 * ROUND].map(Math.round).join(',');
  });
  useLayoutEffect(() => {
    const l = live.current;
    if (!l) return;
    if (mine) {
      const [x, y, w, h] = mine.split(',').map(Number);
      l.read({ x, y, w, h }, town.pic);
    }
    if (door) l.read(door, town.pic);
  }, [town, drawn, mine, door]);
  return (
    <canvas
      ref={canvas}
      className="absolute top-0 left-0"
      style={{ width: town.frame.w * scale, height: town.frame.h * scale, imageRendering: 'pixelated' }}
    />
  );
}
