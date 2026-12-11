// A person's pointer, wheel and keys on a screen view, as screen.input events in the frame's units.
import type { ScreenInput } from '@handline/client';

/** Where a frame of `w`x`h` is drawn, fitted whole inside a box of `bw`x`bh`: its offset and scale. */
export function fitOf({ w, h, bw, bh }: { w: number; h: number; bw: number; bh: number }) {
  const scale = w && h ? Math.min(bw / w, bh / h) : 1;
  return { scale, left: (bw - w * scale) / 2, top: (bh - h * scale) / 2 };
}

/** The frame's and the box's sizes, in their own pixels. */
export type Sizes = { w: number; h: number; bw: number; bh: number };
export type Fit = ReturnType<typeof fitOf>;

/** A zoomed look at a fitted frame: `z` times the fit, its centre `x`, `y` box pixels from the box's. */
export type View = { z: number; x: number; y: number };
export const FITTED: View = { z: 1, x: 0, y: 0 };

/** Keeps the frame over the box: no further than its edge at the box's edge, and centred on a side it does not fill. */
export function clampView({ z, x, y }: View, fit: Fit, { w, h, bw, bh }: Sizes): View {
  const keep = (at: number, size: number, room: number) => {
    const spare = Math.max(0, (size * fit.scale * z - room) / 2);
    return spare && Math.min(spare, Math.max(-spare, at));
  };
  return { z, x: keep(x, w, bw), y: keep(y, h, bh) };
}

/** The view zoomed to `z`, what is at `at` (from the box's centre) staying there. */
export function zoomAt(v: View, z: number, at: { x: number; y: number }): View {
  const k = z / v.z;
  return { z, x: at.x - (at.x - v.x) * k, y: at.y - (at.y - v.y) * k };
}

/** Where the frame is drawn under a view. */
export function viewFit(v: View, fit: Fit, { w, h, bw, bh }: Sizes): Fit {
  const scale = fit.scale * v.z;
  return { scale, left: (bw - w * scale) / 2 + v.x, top: (bh - h * scale) / 2 + v.y };
}

/** A point in the box (its own pixels) in the frame's units, or null outside the frame; `clamp` brings it to the nearest edge instead.
 * `fit`: where the frame is drawn. */
export function toFrame({ px, py, w, h, fit, clamp = false }: { px: number; py: number; w: number; h: number; fit: Fit; clamp?: boolean }) {
  const x = (px - fit.left) / fit.scale;
  const y = (py - fit.top) / fit.scale;
  if (clamp) return { x: Math.round(Math.min(w, Math.max(0, x))), y: Math.round(Math.min(h, Math.max(0, y))) };
  return x < 0 || y < 0 || x > w || y > h ? null : { x: Math.round(x), y: Math.round(y) };
}

/** Alt 1, Ctrl 2, Meta 4, Shift 8. */
export const modifiersOf = (e: { altKey: boolean; ctrlKey: boolean; metaKey: boolean; shiftKey: boolean }) =>
  (e.altKey ? 1 : 0) | (e.ctrlKey ? 2 : 0) | (e.metaKey ? 4 : 0) | (e.shiftKey ? 8 : 0);

const BUTTON = ['left', 'middle', 'right'] as const;

export const mouseOf = (
  action: 'move' | 'down' | 'up',
  at: { x: number; y: number },
  e: { button: number; detail: number },
): ScreenInput =>
  action === 'move'
    ? { kind: 'mouse', action, ...at }
    : { kind: 'mouse', action, ...at, button: BUTTON[e.button] ?? 'left', clicks: Math.max(1, e.detail) };

/** A key down or up; a printable key's down carries the text it types (Enter as \r). */
export function keyOf(
  action: 'down' | 'up',
  e: { key: string; code: string; altKey: boolean; ctrlKey: boolean; metaKey: boolean; shiftKey: boolean },
): ScreenInput {
  const modifiers = modifiersOf(e);
  const types = action === 'down' && !e.ctrlKey && !e.metaKey && (e.key.length === 1 || e.key === 'Enter');
  return { kind: 'key', action, key: e.key, code: e.code, modifiers, ...(types && { text: e.key === 'Enter' ? '\r' : e.key }) };
}
