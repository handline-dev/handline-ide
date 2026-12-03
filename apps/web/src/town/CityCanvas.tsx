// The city's picture, drawn live (live.ts) again whenever the camera moves or a door swings, with its ids and depths packed onto the
// canvases that hide the founder (cover.ts).
import { useLayoutEffect, useRef } from 'react';
import { DoorSwing, type Way } from '#src/town/door.tsx';
import type { Drawn, Town } from '#src/town/cityPicture.ts';
import { liveOf, rendererOf, type Live } from '#src/town/live.ts';

export function CityCanvas({
  town,
  drawn,
  swing,
  scale,
}: {
  town: Town;
  drawn: Drawn;
  /** The door tagged `tag` swinging `way`. */
  swing: { tag: string; way: Way; onDone: () => void } | null;
  scale: number;
}) {
  const canvas = useRef<HTMLCanvasElement>(null);
  const live = useRef<Live | null>(null);
  /** The door swinging and how far, kept for a live drawing made again while it swings. */
  const swung = useRef<Parameters<Live['swing']>[0]>(null);
  useLayoutEffect(() => {
    if (!canvas.current) return;
    const renderer = rendererOf(town.frame.w, town.frame.h, canvas.current);
    const made = liveOf({ renderer, room: town.room, view: town.frame, show: true, doors: town.doors });
    made.swing(swung.current);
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
  return (
    <>
      <canvas
        ref={canvas}
        className="absolute top-0 left-0"
        style={{ width: town.frame.w * scale, height: town.frame.h * scale, imageRendering: 'pixelated' }}
      />
      {swing && (
        <DoorSwing
          key={swing.tag}
          way={swing.way}
          onAngle={(angle) => {
            swung.current = angle === null ? null : { tag: swing.tag, angle, out: false };
            live.current?.swing(swung.current);
            live.current?.draw(drawn.view);
            live.current?.packTo(town.cover.id, town.cover.depth);
          }}
          onDone={swing.onDone}
        />
      )}
    </>
  );
}
