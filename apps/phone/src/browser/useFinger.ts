import { useEffect, useRef, type RefObject } from 'react';
import type { GestureResponderEvent } from 'react-native';
import type { ScreenInput } from '@handline/client';
import { dragPoint, keepLook, pointOf, type Box, type Look } from '#src/browser/frameFit.ts';

export const MOVED = 8; // points a finger travels before a press is a drag
const SECOND_MS = 80; // how long a first finger waits for a second, so a zoom does not press the device
const MOVE_MS = 16;

type Touches = GestureResponderEvent['nativeEvent']['touches'];
export const spread = (t: Touches) => Math.hypot(t[0].pageX - t[1].pageX, t[0].pageY - t[1].pageY);
/** The fingers down on this view: iOS names those on a button beside it too. */
const own = ({ nativeEvent: { touches, changedTouches } }: GestureResponderEvent) =>
  touches.filter((t) => t.target === changedTouches[0].target);
const middle = (t: Touches) => ({ x: (t[0].pageX + t[1].pageX) / 2, y: (t[0].pageY + t[1].pageY) / 2 });

type Touch = {
  /** wait: down, but it may be the first of two; view: two fingers. */
  phase: 'none' | 'wait' | 'down' | 'view';
  x: number;
  y: number;
  sent: number;
  spread: number;
  middle: { x: number; y: number };
  look: Look;
};

/** A held device's touches, only those that began on it: one finger is the finger on it, pressed, moved and let go as it goes; two zoom the picture and move it. */
export function useFinger({
  of,
  origin,
  measure,
  setLook,
  mark,
  send,
}: {
  of: { look: Look; frame: Box; box: Box };
  origin: RefObject<{ x: number; y: number }>;
  measure: () => void;
  setLook: (look: Look) => void;
  mark: (x: number, y: number) => void;
  send?: (event: ScreenInput) => void;
}) {
  const at = useRef<Touch>({
    phase: 'none',
    x: 0,
    y: 0,
    sent: 0,
    spread: 1,
    middle: { x: 0, y: 0 },
    look: of.look,
  });
  const timer = useRef<ReturnType<typeof setTimeout>>(undefined);
  useEffect(() => () => clearTimeout(timer.current), []);
  const local = (x: number, y: number) => ({ px: x - origin.current.x, py: y - origin.current.y });
  const mouse = (action: 'down' | 'move' | 'up', point: { x: number; y: number }) =>
    send?.(action === 'move' ? { kind: 'mouse', action, ...point } : { kind: 'mouse', action, button: 'left', clicks: 1, ...point });
  /** The finger where it is now, let go or moved. */
  const drag = (action: 'move' | 'up') => {
    const p = local(at.current.x, at.current.y);
    mouse(action, dragPoint(p, of));
  };
  const press = () => {
    clearTimeout(timer.current);
    const p = local(at.current.x, at.current.y);
    const point = pointOf(p, of);
    at.current.phase = point ? 'down' : 'none';
    if (!point) return;
    mark(p.px, p.py);
    mouse('down', point);
  };
  /** The end of what the finger did, when the device was pressed. */
  const lift = () => {
    if (at.current.phase === 'down') drag('up');
  };
  return {
    start: (e: GestureResponderEvent) => {
      const t = own(e);
      const a = at.current;
      if (t.length === 1) {
        Object.assign(a, { phase: 'wait', x: t[0].pageX, y: t[0].pageY });
        measure();
        clearTimeout(timer.current);
        timer.current = setTimeout(press, SECOND_MS);
      } else if (t.length === 2) {
        clearTimeout(timer.current);
        lift();
        Object.assign(a, { phase: 'view', spread: spread(t) || 1, middle: middle(t), look: of.look });
      }
    },
    move: (e: GestureResponderEvent) => {
      const t = own(e);
      const a = at.current;
      if (a.phase === 'view') {
        if (t.length < 2) return;
        const m = middle(t);
        const look = { zoom: a.look.zoom * (spread(t) / a.spread), x: a.look.x + m.x - a.middle.x, y: a.look.y + m.y - a.middle.y };
        setLook(keepLook(look, of.frame, of.box));
        return;
      }
      const { pageX, pageY } = t[0];
      if (a.phase === 'wait') {
        if (Math.hypot(pageX - a.x, pageY - a.y) < MOVED) return;
        press();
      }
      if (a.phase !== 'down') return;
      a.x = pageX;
      a.y = pageY;
      const now = Date.now();
      if (now - a.sent < MOVE_MS) return;
      a.sent = now;
      drag('move');
    },
    end: (e: GestureResponderEvent) => {
      if (own(e).length) return;
      if (at.current.phase === 'wait') press();
      lift();
      at.current.phase = 'none';
    },
    /** iOS took the touch for itself: what was pressed is let go, and nothing is pressed for it. */
    cancel: () => {
      clearTimeout(timer.current);
      lift();
      at.current.phase = 'none';
    },
  };
}
