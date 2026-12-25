// A picture on the viewer: sized to what shows on screen, and zoomed in or back out by a double tap.
import { useRef, useState, type ComponentRef } from 'react';
import { type GestureResponderEvent, type ScrollView } from 'react-native';

type Shape = { width: number; height: number };

const WITHIN = 320; // ms between the two taps
const NEAR = 40; // points between them
const TAP = { ms: 300, move: 10 };
const IN = 2.5;

export function useZoomTaps(frame: Shape) {
  const [shape, setShape] = useState<Shape>();
  // The content is the picture as it sits on screen, so a zoomed picture pans only to its own edges, not into the black around it.
  const fit = shape ? Math.min(frame.width / shape.width, frame.height / shape.height) : 0;
  const whole = shape ? { width: shape.width * fit, height: shape.height * fit } : frame;
  const scroll = useRef<ComponentRef<typeof ScrollView>>(null);
  const last = useRef({ at: 0, x: 0, y: 0 });
  const down = useRef({ x: 0, y: 0, at: 0 });
  const zoom = useRef(1);

  const doubled = (x: number, y: number) => {
    const before = last.current;
    const now = Date.now();
    const twice = now - before.at < WITHIN && Math.abs(x - before.x) < NEAR && Math.abs(y - before.y) < NEAR;
    last.current = { at: twice ? 0 : now, x, y };
    if (!twice) return;
    if (zoom.current > 1.01) return scroll.current?.scrollResponderZoomTo({ x: 0, y: 0, ...whole, animated: true });
    const width = whole.width / IN;
    const height = whole.height / IN;
    const at = (v: number, size: number, all: number) => Math.max(0, Math.min(all - size, v - size / 2));
    scroll.current?.scrollResponderZoomTo({ x: at(x, width, whole.width), y: at(y, height, whole.height), width, height, animated: true });
  };

  const touches = {
    onTouchStart: (e: GestureResponderEvent) => void (down.current = { x: e.nativeEvent.pageX, y: e.nativeEvent.pageY, at: Date.now() }),
    onTouchEnd: (e: GestureResponderEvent) => {
      const { pageX, pageY, locationX, locationY } = e.nativeEvent;
      const moved = Math.abs(pageX - down.current.x) + Math.abs(pageY - down.current.y);
      if (moved < TAP.move && Date.now() - down.current.at < TAP.ms) doubled(locationX, locationY);
    },
  };
  return {
    scroll,
    whole,
    touches,
    onLoad: (e: { source: Shape }) => setShape(e.source),
    setZoom: (to: number) => void (zoom.current = to),
  };
}
