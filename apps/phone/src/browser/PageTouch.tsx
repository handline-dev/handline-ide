import { useRef, useState, type ComponentRef } from 'react';
import { StyleSheet, View, type GestureResponderEvent, type LayoutChangeEvent } from 'react-native';
import { Image } from 'expo-image';
import type { ScreenFrame, ScreenInput } from '@handline/client';
import { fitScale, keepLook, pointOf, WHOLE, type Box, type Look } from '#src/browser/frameFit.ts';
import { MOVED, spread, useFinger } from '#src/browser/useFinger.ts';
import { useTheme } from '#src/ui/theme.ts';

const SPOT = 44;

/** A page's picture in its box. Held (`send` given): a press is a click, a drag scrolls the page, two fingers zoom the picture, and a
 *  zoomed picture is dragged to look around. `finger`: a device, where one finger is the finger on it. Not held: the picture only, whole. `onBox` is told the box's size. */
export function PageTouch({
  frame,
  send,
  edge,
  finger = false,
  onBox,
}: {
  frame: ScreenFrame;
  send?: (event: ScreenInput) => void;
  edge: boolean;
  finger?: boolean;
  onBox?: (box: Box) => void;
}) {
  const theme = useTheme();
  const [box, setBox] = useState<Box>({ width: 0, height: 0 });
  const [look, setLook] = useState<Look>(WHOLE);
  const [spot, setSpot] = useState<{ x: number; y: number; n: number } | null>(null);
  const origin = useRef({ x: 0, y: 0 });
  const ref = useRef<ComponentRef<typeof View>>(null);
  const gesture = useRef({ x: 0, y: 0, moved: false, spread: 0, zoom: 1, look: WHOLE, wheelAt: 0 });
  const held = !!send;
  if (!held && look !== WHOLE) setLook(WHOLE); // given back: nobody here can zoom it out again
  const mark = (x: number, y: number) => {
    const n = Date.now();
    setSpot({ x, y, n });
    setTimeout(() => setSpot((p) => (p?.n === n ? null : p)), 450);
  };
  const measure = () => ref.current?.measureInWindow((x, y) => (origin.current = { x, y }));
  const touch = useFinger({ of: { look, frame, box }, origin, measure, setLook, mark, send });
  const start = (e: GestureResponderEvent) => {
    const t = e.nativeEvent.touches;
    if (t.length === 1) {
      gesture.current = { x: t[0].pageX, y: t[0].pageY, moved: false, spread: 0, zoom: look.zoom, look, wheelAt: 0 };
      measure();
    } else if (t.length === 2) {
      gesture.current.moved = true;
      gesture.current.spread = spread(t);
      gesture.current.zoom = look.zoom;
    }
  };
  const move = (e: GestureResponderEvent) => {
    const g = gesture.current;
    const t = e.nativeEvent.touches;
    if (t.length >= 2) {
      if (!g.spread) g.spread = spread(t);
      g.moved = true;
      g.x = t[0].pageX;
      g.y = t[0].pageY;
      const next = keepLook({ ...look, zoom: g.zoom * (spread(t) / g.spread) }, frame, box);
      g.look = next;
      setLook(next);
      return;
    }
    const dx = t[0].pageX - g.x;
    const dy = t[0].pageY - g.y;
    if (!g.moved && Math.hypot(dx, dy) < MOVED) return;
    g.moved = true;
    if (look.zoom > 1) {
      setLook(keepLook({ ...g.look, x: g.look.x + dx, y: g.look.y + dy }, frame, box));
      return;
    }
    // A finger moving up scrolls the page down: the wheel's delta is the other way, in the page's units.
    const now = Date.now();
    if (now - g.wheelAt < 50) return;
    g.wheelAt = now;
    send?.({ kind: 'wheel', x: frame.width / 2, y: frame.height / 2, dx: 0, dy: -dy / fitScale(frame, box) });
    g.x = t[0].pageX;
    g.y = t[0].pageY;
    g.look = look;
  };
  const end = (e: GestureResponderEvent) => {
    if (e.nativeEvent.touches.length) return;
    const g = gesture.current;
    if (g.moved) {
      g.spread = 0;
      return;
    }
    const px = e.nativeEvent.changedTouches[0].pageX - origin.current.x;
    const py = e.nativeEvent.changedTouches[0].pageY - origin.current.y;
    const at = pointOf({ px, py }, { look, frame, box });
    if (!at) return;
    mark(px, py);
    send?.({ kind: 'mouse', action: 'move', ...at });
    send?.({ kind: 'mouse', action: 'down', button: 'left', clicks: 1, ...at });
    send?.({ kind: 'mouse', action: 'up', button: 'left', clicks: 1, ...at });
  };
  const layout = (e: LayoutChangeEvent) => {
    const { width, height } = e.nativeEvent.layout;
    setBox({ width, height });
    onBox?.({ width, height });
  };
  const on = finger ? touch : { start, move, end };
  const scale = fitScale(frame, box);
  return (
    <View
      ref={ref}
      onLayout={layout}
      style={s.box}
      onTouchStart={held ? on.start : undefined}
      onTouchMove={held ? on.move : undefined}
      onTouchEnd={held ? on.end : undefined}
      onTouchCancel={held && finger ? touch.cancel : undefined}
    >
      {box.width > 0 && (
        <View
          pointerEvents="none"
          style={[
            s.page,
            {
              width: frame.width * scale,
              height: frame.height * scale,
              borderColor: theme.accent,
              borderWidth: edge ? 3 : 0,
              transform: [{ translateX: look.x }, { translateY: look.y }, { scale: look.zoom }],
            },
          ]}
        >
          <Image source={{ uri: `data:image/jpeg;base64,${frame.data}` }} contentFit="fill" style={s.fill} />
        </View>
      )}
      {spot && (
        <View
          key={spot.n}
          pointerEvents="none"
          style={[
            s.spot,
            { left: spot.x - SPOT / 2, top: spot.y - SPOT / 2, borderColor: theme.accent, backgroundColor: theme.accentWash },
          ]}
        />
      )}
    </View>
  );
}

const s = StyleSheet.create({
  box: { flex: 1, alignItems: 'center', justifyContent: 'center', overflow: 'hidden' },
  page: { backgroundColor: '#fff' },
  fill: { flex: 1 },
  spot: { position: 'absolute', width: SPOT, height: SPOT, borderRadius: SPOT / 2, borderWidth: 2 },
});
