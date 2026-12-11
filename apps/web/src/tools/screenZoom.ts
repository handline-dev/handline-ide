// A pinch that zooms an agent's screen toward the pointer, and the scroll that pans it while zoomed.
import { useGesture } from '@use-gesture/react';
import { useState, type RefObject } from 'react';
import { clampView, FITTED, zoomAt, type Fit, type Sizes, type View } from '#src/tools/screenInput.ts';

const MAX_ZOOM = 4;

/** `pan` moves a zoomed view by a scroll and says whether it moved: at its edge, or fitted, the scroll is the screen's own. */
export function useScreenZoom({ box, fit, sizes }: { box: RefObject<HTMLDivElement | null>; fit: Fit; sizes: Sizes | null }) {
  const [asked, setView] = useState<View>(FITTED);
  const view = sizes ? clampView(asked, fit, sizes) : FITTED;
  useGesture(
    {
      // Fingers on a touch screen press in the agent's screen; only a trackpad's pinch zooms.
      onPinch: ({ event, origin: [ox, oy], offset: [z] }) => {
        if (!sizes || !(event.type === 'wheel' || event.type.startsWith('gesture'))) return;
        const r = box.current!.getBoundingClientRect();
        setView((v) => zoomAt(clampView(v, fit, sizes), z, { x: ox - r.left - r.width / 2, y: oy - r.top - r.height / 2 }));
      },
    },
    { target: box, eventOptions: { passive: false }, pinch: { from: () => [view.z, 0], scaleBounds: { min: 1, max: MAX_ZOOM } } },
  );
  const pan = (dx: number, dy: number) => {
    if (!sizes || view.z === 1) return false;
    const to = clampView({ ...view, x: view.x - dx, y: view.y - dy }, fit, sizes);
    // The way it mostly scrolls decides, so a slight drift sideways at the edge does not keep the scroll from the screen.
    if (Math.abs(dy) >= Math.abs(dx) ? to.y === view.y : to.x === view.x) return false;
    setView(to);
    return true;
  };
  return { view, pan, reset: () => setView(FITTED) };
}
