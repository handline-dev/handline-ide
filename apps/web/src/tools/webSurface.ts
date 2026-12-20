// A page is drawn inside its tab's slot, so its window's fade, blur, clipping and stacking reach it as any tab's. Moving a <webview>
// makes Electron load its page anew, so it stays in the keeper (the hidden layer); its surface, the iframe in its open shadow root, is
// carried in a frame of ours that Element.moveBefore moves between slots, which keeps the page live.
import { hiding } from '#src/tools/webAgents.ts';
import { sized, UNLAID } from '#src/tools/webBox.ts';

type Box = { width: number; height: number };
/** Chromium's state-keeping move, not yet in TypeScript's DOM types. */
type Mover = HTMLElement & { moveBefore?: (node: Node, child: Node | null) => void };

let keeper: HTMLElement | null = null;
const frames = new Map<string, HTMLDivElement>();
/** Moves a webview's surface into its frame, again whenever the frame comes back into the document without it. */
const takes = new WeakMap<HTMLDivElement, () => void>();
/** The size each page was last drawn at, kept while it is out of view so an agent working in it sees no resize. */
const drawnAt = new Map<string, Box>();

/** The keeper's ref: frames made before it was there go in now. */
export function keepIn(el: HTMLElement | null) {
  keeper = el;
  if (el) for (const frame of frames.values()) if (!frame.isConnected) put(el, frame);
}

/** The hidden layer, once at the app's root: at the window's corner, so a page an agent works in out of view keeps a real size. */
export const KEEPER = { position: 'fixed', left: 0, top: 0, width: 0, height: 0, pointerEvents: 'none' } as const;
/** The webview in the keeper: its surface moves into the frame once the page is attached. */
export const WEBVIEW_STYLE = { position: 'absolute', width: 0, height: 0, visibility: 'hidden' } as const;
/** An iframe's page, which draws in its frame itself. White under the page, as a browser draws one that sets no background. */
export const IFRAME_STYLE = { flex: '1 1 auto', border: 0, background: 'white' } as const;
/** Over the page in its frame, taking no click but its label's. */
export const MARKS = { position: 'absolute', inset: 0, pointerEvents: 'none' } as const;

export const surfaces = {
  /** A new frame for a page, hidden. */
  frame(): HTMLDivElement {
    const frame = document.createElement('div');
    Object.assign(frame.style, { display: 'flex', visibility: 'hidden', background: 'white' });
    return frame;
  },
  /** The tab's page is drawn in `frame`, kept in the keeper until its slot shows it. */
  add(tab: string, frame: HTMLDivElement) {
    frames.set(tab, frame);
    if (keeper) put(keeper, frame);
  },
  remove(tab: string, frame: HTMLDivElement) {
    if (frames.get(tab) === frame) frames.delete(tab);
    drawnAt.delete(tab);
    frame.remove();
  },
  entries: () => frames.entries(),
  /** Where the frame is now: the element it is drawn in, the keeper's included. */
  at: (frame: HTMLDivElement) => frame.parentElement,
  keeper: () => keeper,
  /** The slot `box` goes: the page drawn in it moves to the keeper first, as a page taken out of the document is gone. */
  leave(tab: string, box: HTMLElement) {
    const frame = frames.get(tab);
    if (frame?.parentElement === box && keeper) put(keeper, frame);
  },
  /** Draws the frame in its tab's slot, cut to `size` where an agent set one; a failed page is hidden, or faint for its agent. */
  show(
    tab: string,
    { slot, r }: { slot: HTMLElement; r: Box },
    o: { size: Box | null; failed: boolean; driven: boolean; through: boolean },
  ) {
    const frame = frames.get(tab);
    if (!frame) return;
    if (frame.parentElement !== slot) put(slot, frame);
    const b = sized({ left: 0, top: 0, width: r.width, height: r.height }, o.size);
    drawnAt.set(tab, { width: b.width, height: b.height });
    Object.assign(frame.style, {
      position: 'absolute',
      inset: '0',
      margin: 'auto',
      width: o.size ? `${b.width}px` : '100%',
      height: o.size ? `${b.height}px` : '100%',
      outline: o.size ? '1px solid var(--color-border)' : '',
      // A page whose load failed is hidden, so its slot shows why in place of the webview's blank page.
      ...hiding({ shown: !o.failed, driven: o.driven }),
      pointerEvents: o.through || o.failed ? 'none' : 'auto',
    });
  },
  /** Keeps the frame out of view; one an agent works in stays drawn, faintly, at the size it had. Returns that size. */
  park(tab: string, o: { size: Box | null; driven: boolean }): Box {
    const box = drawnAt.get(tab) ?? o.size ?? UNLAID;
    const frame = frames.get(tab);
    if (!frame) return box;
    if (keeper && frame.parentElement !== keeper) put(keeper, frame);
    Object.assign(frame.style, {
      position: 'absolute',
      inset: '',
      margin: '',
      width: `${box.width}px`,
      height: `${box.height}px`,
      outline: '',
      ...hiding({ shown: false, driven: o.driven }),
      pointerEvents: 'none',
    });
    return box;
  },
  /** True once the page has been drawn at a size of its own. */
  drawn: (tab: string) => drawnAt.has(tab),
};

/** Moves the webview's surface into `frame` each time Electron attaches a page to it, until the answer is called. */
export function carrySurface(webview: HTMLElement, frame: HTMLDivElement): () => void {
  const take = () => {
    const inner = webview.shadowRoot?.querySelector('iframe');
    if (!inner || !frame.isConnected) return;
    for (const old of frame.querySelectorAll(':scope > iframe')) if (old !== inner) old.remove();
    put(frame, inner, frame.firstChild);
  };
  let attached = false;
  const attach = () => {
    attached = true;
    take();
  };
  const again = () => void (attached && take());
  webview.addEventListener('did-attach', attach);
  takes.set(frame, again);
  return () => {
    webview.removeEventListener('did-attach', attach);
    if (takes.get(frame) === again) takes.delete(frame);
  };
}

/** A node moved within the document keeps its page; one out of it has none left to keep, as has any move where moveBefore is missing. */
function put(to: HTMLElement, node: HTMLElement, before: Node | null = null) {
  const mover = to as Mover;
  if (to.isConnected && node.isConnected && mover.moveBefore) mover.moveBefore(node, before);
  else to.insertBefore(node, before);
  if (node instanceof HTMLDivElement && node.isConnected && !node.querySelector(':scope > iframe')) takes.get(node)?.();
}
