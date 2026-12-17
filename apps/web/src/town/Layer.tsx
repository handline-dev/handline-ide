import type { ReactNode } from 'react';

/** One layer of what is drawn over or under the office's pictures, in the pictures' own pixels; it takes no clicks. `shown`: how much it
 *  shows, fading out with the people as the office is arranged; gone at 0. */
export function Layer({
  drawn,
  scale,
  shown = 1,
  children,
}: {
  drawn: { w: number; h: number };
  scale: number;
  shown?: number;
  children: ReactNode;
}) {
  if (shown <= 0) return null;
  return (
    <svg
      width={drawn.w * scale}
      height={drawn.h * scale}
      viewBox={`0 0 ${drawn.w} ${drawn.h}`}
      className="pointer-events-none absolute top-0 left-0 overflow-visible"
      style={shown < 1 ? { opacity: shown } : undefined}
    >
      {children}
    </svg>
  );
}
