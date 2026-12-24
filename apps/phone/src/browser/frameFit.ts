// Where a page's frame is drawn in its box and which point of the page a press on the box is, in the frame's own units.
export type Box = { width: number; height: number };
/** A zoomed look: `zoom` times the whole-frame fit, moved `x`, `y` points from the centre. */
export type Look = { zoom: number; x: number; y: number };
export const WHOLE: Look = { zoom: 1, x: 0, y: 0 };
export const MOST_ZOOM = 4;

/** Points per frame unit when the frame fits whole inside the box. */
export const fitScale = (frame: Box, box: Box) =>
  frame.width && frame.height ? Math.min(box.width / frame.width, box.height / frame.height) : 1;

/** Keeps the zoomed frame over the box: no further than its edge at the box's edge, centred on a side it does not fill. */
export function keepLook(look: Look, frame: Box, box: Box): Look {
  const zoom = Math.min(MOST_ZOOM, Math.max(1, look.zoom));
  const scale = fitScale(frame, box) * zoom;
  const keep = (at: number, size: number, room: number) => {
    const spare = Math.max(0, (size * scale - room) / 2);
    return Math.min(spare, Math.max(-spare, at));
  };
  return { zoom, x: keep(look.x, frame.width, box.width), y: keep(look.y, frame.height, box.height) };
}

/** The page's point under a press at (`px`, `py`) in the box's points, null off the frame. */
export function pointOf(p: { px: number; py: number }, of: { look: Look; frame: Box; box: Box }): { x: number; y: number } | null {
  const { look, frame, box } = of;
  const scale = fitScale(frame, box) * look.zoom;
  const x = (p.px - (box.width - frame.width * scale) / 2 - look.x) / scale;
  const y = (p.py - (box.height - frame.height * scale) / 2 - look.y) / scale;
  return x < 0 || y < 0 || x > frame.width || y > frame.height ? null : { x: Math.round(x), y: Math.round(y) };
}
