// Over a thing the city draws in SVG: an HTML box the size of `box`, since the browser drags only HTML, so the thing drags like a tab.
// It takes the pointer, so a click on it goes to the group it is in.
import { dragsOpen } from '#src/ui/dnd.tsx';
import type { Box } from '#src/town/people.ts';

export function DragSpot({ box, opens, title }: { box: Box; opens: string; title: string }) {
  return (
    <foreignObject x={box.x} y={box.y} width={box.w} height={box.h}>
      <div className="size-full" {...dragsOpen(opens, title)} />
    </foreignObject>
  );
}
