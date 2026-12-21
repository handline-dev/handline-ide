// The mouse of an agent or a watch, which comes as DevTools commands for the page: each event goes to the frame under it, as the
// person's own does (input.ts).
import { frameAt, framesOf, type FrameAt, type FramedPage } from '#src/web-paint/frames.ts';

const MOUSE = 'Input.dispatchMouseEvent';
const DRAG = 'Input.dispatchDragEvent';
export const isMouse = (method: string) => method === MOUSE || method === DRAG;

type Params = Record<string, unknown>;

/** The frame that runs apart each page's mouse was last given to. */
const over = new WeakMap<FramedPage, FrameAt | null>();

/** Whether the event stays in the frame the button went down in: a release, a move with a button held, or a drag begun there. */
const held = (method: string, p: Params) =>
  method === DRAG || p.type === 'mouseReleased' || (p.type === 'mouseMoved' && Boolean(p.buttons));

/** Finds the frame a mouse or drag event is for, and gives what sends it there. */
export async function mouseTo(page: FramedPage, method: string, params: Params): Promise<() => Promise<unknown>> {
  const at = { x: Number(params.x), y: Number(params.y) };
  const was = over.get(page) ?? null;
  const found = held(method, params) ? was : await frameAt(page, at, 1); // DevTools' points are the page's own at any zoom
  if (found === undefined && was && params.type === 'mousePressed') throw new Error('the page did not answer');
  const now = found === undefined ? was : found; // no answer: where it was
  const apart = (to: FrameAt, p: Params, by = MOUSE) => framesOf(page).ask(by, p, to.session);
  return async () => {
    over.set(page, now);
    // the frame it left, and the page it went in from, hear of a move, so nothing in them stays hovered; the event
    // waits on neither, as its mark is timed
    if (was && was.session !== now?.session) void apart(was, { type: 'mouseMoved', x: -1, y: -1 }).catch(() => undefined);
    if (!now) return page.debugger.sendCommand(method, params);
    if (!was) void page.debugger.sendCommand(MOUSE, { type: 'mouseMoved', ...at }).catch(() => undefined);
    const given = apart(now, { ...params, ...now.to(at) }, method);
    return params.type === 'mouseReleased' ? given.catch(() => undefined) : given; // its press may have closed the frame
  };
}
