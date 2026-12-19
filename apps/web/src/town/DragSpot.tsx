// Over a thing the city draws in SVG: an HTML box the size of `box`, since the browser drags only HTML, so the thing drags like a tab.
// It takes the pointer, so a click on it goes to the group it is in.
import type { DragEvent } from 'react';
import { dragsOpen } from '#src/ui/dnd.tsx';
import type { Box } from '#src/town/people.ts';

/** `onStart` and `onEnd` hear the drag begin and end. */
export function DragSpot({
  box,
  opens,
  title,
  onStart,
  onEnd,
}: {
  box: Box;
  opens: string;
  title: string;
  onStart?: () => void;
  onEnd?: () => void;
}) {
  const drag = dragsOpen(opens, title);
  const start = (e: DragEvent) => {
    drag.onDragStart(e);
    onStart?.();
  };
  return (
    <foreignObject x={box.x} y={box.y} width={box.w} height={box.h}>
      <div className="size-full" {...drag} onDragStart={start} onDragEnd={onEnd} />
    </foreignObject>
  );
}
