// The city's picture, drawn live (live.ts) again whenever the camera moves, with its ids and depths packed onto the canvases that hide the
// founder (cover.ts), and read back round a swinging door before what is drawn over it looks at those pixels.
import { useLayoutEffect, useRef } from 'react';
import type { Drawn, Town } from '#src/town/cityPicture.ts';
import { liveOf, rendererOf, type Live } from '#src/town/live.ts';
import type { Box } from '#src/town/people.ts';

export function CityCanvas({ town, drawn, door, scale }: { town: Town; drawn: Drawn; door: Box | null; scale: number }) {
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
  // Layout effects run in the tree's order, so the cover is drawn before the founder's (figures.tsx) takes it.
  useLayoutEffect(() => {
    live.current?.draw(drawn.view);
    live.current?.packTo(town.cover.id, town.cover.depth);
  }, [town, drawn]);
  useLayoutEffect(() => {
    if (door) live.current?.read(door, town.pic);
  }, [town, drawn, door]);
  return (
    <canvas
      ref={canvas}
      className="absolute top-0 left-0"
      style={{ width: town.frame.w * scale, height: town.frame.h * scale, imageRendering: 'pixelated' }}
    />
  );
}
