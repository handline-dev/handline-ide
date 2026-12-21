// The frames of a page that run apart from it, as one from another site does in a process of its own (a card field, a sign-in box).
// Electron gives an offscreen page's mouse and keys to the page's own process alone, and DevTools finds no such frame under a point
// either: so the frame under the mouse is looked up here, and its input goes to its own DevTools session, at its own coordinates.

/** The page's debugger, a frame's own session named when it is for that. */
export type FrameSend = (method: string, params: Record<string, unknown>, session?: string) => Promise<unknown>;
export type Point = { x: number; y: number };
/** A frame that runs apart: its session, and where a point of the page's view is in the frame's. */
export interface FrameAt {
  session: string;
  to(at: Point): Point;
}

/** The part of a frame (Electron's WebFrameMain) this reads. */
export interface FrameLike {
  readonly processId: number;
  readonly parent: FrameLike | null;
}

/** The part of a page (Electron's WebContents) its frames are found by. */
export interface FramedPage {
  readonly mainFrame: { readonly framesInSubtree: readonly FrameLike[] };
  debugger: { sendCommand(method: string, params?: object, session?: string): Promise<unknown> };
}

/** Whether the frame gets no input given to its page: it, or a frame it is in, runs in another process than the one around it. */
export function apart(frame: FrameLike | null): boolean {
  for (let f = frame; f?.parent; f = f.parent) if (f.processId !== f.parent.processId) return true;
  return false;
}

type Box = { content: number[]; border: number[]; width: number; height: number };

/** Where a point is in the box's content, by the box's own measure (it may be scaled or turned), and whether it is inside. */
export function within({ content: c, border: b, width, height }: Box, p: Point): { inside: boolean; at: Point } {
  const across = { x: c[2] - c[0], y: c[3] - c[1] };
  const down = { x: c[6] - c[0], y: c[7] - c[1] };
  const from = { x: p.x - c[0], y: p.y - c[1] };
  const area = across.x * down.y - across.y * down.x;
  const u = (from.x * down.y - from.y * down.x) / area;
  const v = (across.x * from.y - across.y * from.x) / area;
  // The box's width and height are its border's, before any transform: the content's share of them is its own size.
  const w = (width * Math.hypot(across.x, across.y)) / Math.hypot(b[2] - b[0], b[3] - b[1]);
  const h = (height * Math.hypot(down.x, down.y)) / Math.hypot(b[6] - b[0], b[7] - b[1]);
  return { inside: u >= 0 && u < 1 && v >= 0 && v < 1, at: { x: u * w, y: v * h } };
}

/** How long a command waits for its answer: a frame that hangs does not stop the page's input. */
const ANSWER_MS = 1000;

const known = new WeakMap<FramedPage, PageFrames>();

/** The page's frames, the same for all who give it input: each frame is attached to once. */
export function framesOf(page: FramedPage): PageFrames {
  let frames = known.get(page);
  if (!frames) known.set(page, (frames = new PageFrames((method, params, session) => page.debugger.sendCommand(method, params, session))));
  return frames;
}

/** PageFrames.under, asked only of a page with a frame that runs apart. */
export const frameAt = async (page: FramedPage, at: Point, zoom: number): Promise<FrameAt | null | undefined> =>
  page.mainFrame.framesInSubtree.some(apart) ? framesOf(page).under(at, zoom) : null;

export class PageFrames {
  /** The session of each frame attached to, by the frame's id. */
  private sessions = new Map<string, string>();
  /** The sessions ('' the page's own) that still owe an answer past its time, with how many. */
  private owed = new Map<string, number>();
  private send: FrameSend;
  constructor(send: FrameSend) {
    this.send = send;
  }

  /** Sends a command and gives its answer; null where none came in time, or at once while the session owes one. */
  async ask(method: string, params: Record<string, unknown> = {}, session?: string): Promise<unknown> {
    const at = session ?? '';
    const said = this.send(method, params, session);
    let timer: ReturnType<typeof setTimeout> | undefined;
    const late = new Promise<null>((r) => (timer = setTimeout(() => r(null), this.owed.has(at) ? 0 : ANSWER_MS)));
    const answer = await Promise.race([said, late]).finally(() => clearTimeout(timer));
    if (answer === null) this.owes(at, said);
    return answer;
  }

  private owes(at: string, said: Promise<unknown>): void {
    this.owed.set(at, (this.owed.get(at) ?? 0) + 1);
    const paid = () => {
      const left = this.owed.get(at)! - 1;
      if (left) this.owed.set(at, left);
      else this.owed.delete(at);
    };
    said.then(paid, paid);
  }

  /** The innermost frame that runs apart under a point of the page's view (drawn at `zoom`): null when the page itself is there,
   * undefined when the page does not answer. */
  async under(at: Point, zoom: number): Promise<FrameAt | null | undefined> {
    try {
      return await this.find(at, zoom);
    } catch {
      this.sessions.clear(); // a session ended: its frame went elsewhere, or the page's developer tools were opened
      return this.find(at, zoom).catch(() => null);
    }
  }

  private async find(at: Point, zoom: number): Promise<FrameAt | null | undefined> {
    let found: FrameAt | null = null;
    let to = (p: Point): Point => ({ x: p.x / zoom, y: p.y / zoom });
    for (;;) {
      const session: string | undefined = found?.session;
      const silent = found ?? undefined; // a frame that does not answer is given the input all the same
      if (this.owed.has(session ?? '')) return silent;
      const p = to(at);
      const spot = { x: Math.floor(p.x), y: Math.floor(p.y) };
      const hit = (await this.ask('DOM.getNodeForLocation', spot, session)) as { backendNodeId: number; frameId: string } | null;
      if (!hit) return silent;
      const { backendNodeId } = hit;
      const told = (await this.ask('DOM.describeNode', { backendNodeId }, session)) as { node: { frameId?: string } } | null;
      if (!told) return silent;
      const { frameId } = told.node;
      if (!frameId || frameId === hit.frameId) return found; // not a frame's element, or one's own document
      const box = (await this.ask('DOM.getBoxModel', { backendNodeId }, session)) as { model: Box } | null;
      if (!box) return silent;
      if (!within(box.model, p).inside) return found; // its border
      const inner = await this.session(frameId);
      if (!inner) return found;
      const outer = to;
      to = (q) => within(box.model, outer(q)).at;
      found = { session: inner, to };
    }
  }

  /** The frame's session, attached to once; null for a frame that does not run apart (one still loading). */
  private async session(frameId: string): Promise<string | null> {
    const had = this.sessions.get(frameId);
    if (had) return had;
    // A frame can be attached to only once the browser has listed it. Auto-attach finds it too, but the element pick turns that on and
    // off on this debugger for its own (pick.ts).
    await this.ask('Target.getTargets');
    const given = await this.ask('Target.attachToTarget', { targetId: frameId, flatten: true }).catch(() => null);
    const sessionId = (given as { sessionId: string } | null)?.sessionId ?? null;
    if (sessionId) this.sessions.set(frameId, sessionId);
    return sessionId;
  }
}
