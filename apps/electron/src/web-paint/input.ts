// The window's input for a web tab's offscreen page. Mouse, wheel and keys go by sendInputEvent; what that cannot do goes through the
// page's DevTools: an input method's composition (Korean), a drag inside the page, files dragged in from Finder, and all that is for a
// frame from another site (frames.ts). Every event waits for the one before, so a composition and the key after it arrive in order.
import { devtoolsEvent } from '#src/devtools-input.ts';
import type { FrameAt, Point } from '#src/web-paint/frames.ts';
import type { BrowserAct, PageInputEvent } from '#src/web-paint/types.ts';

/** An input event as main gets it: a file drag carries paths (api.ts turns the page's Files into them). */
export type WebPaintInput =
  Exclude<PageInputEvent, { type: 'files' }> | (Omit<Extract<PageInputEvent, { type: 'files' }>, 'files'> & { files: string[] });

/** The part of an offscreen page's webContents this needs; `command` is its debugger's sendCommand. */
export interface InputPage {
  sendInputEvent(e: Record<string, unknown>): void;
  focus(): void;
  debuggerAttached(): boolean;
  zoomFactor(): number;
  /** A DevTools command, which waits for its answer only so long. */
  command(method: string, params?: Record<string, unknown>, session?: string): Promise<unknown>;
  /** The frame that runs apart from the page under a point of it, null for none, undefined when the page does not answer. */
  frameAt(at: Point): Promise<FrameAt | null | undefined>;
  /** Whether the page's own focus is in a frame that runs apart from it. */
  typesApart(): boolean;
  /** A key of the person's goes to such a frame, of which Electron fires no event. */
  typedApart(): void;
  /** Gives the page a browser key (Cmd+[) by `send`, as the page has it first; whether the page took it (page-key.ts). */
  takes(send: () => void): Promise<boolean>;
  /** The page left a browser key alone: its act is the tab's. */
  leftAlone(act: BrowserAct): void;
}

const ACTS = ['find', 'address', 'back', 'forward', 'zoom-in', 'zoom-out', 'zoom-reset'];
const MODS = ['shift', 'control', 'alt', 'meta', 'isAutoRepeat', 'capsLock'];
const MOUSE = ['mouseDown', 'mouseUp', 'mouseMove', 'mouseEnter', 'mouseLeave'];
const MAX_TEXT = 4096;
const MAX_FILES = 64;
const isNum = (v: unknown): v is number => typeof v === 'number' && Number.isFinite(v);
const isText = (v: unknown, max = MAX_TEXT): v is string => typeof v === 'string' && v.length <= max;
const isMods = (v: unknown) =>
  v === undefined || (Array.isArray(v) && v.length <= MODS.length && v.every((m) => MODS.includes(m as string)));
const isCount = (v: unknown) => v === undefined || (Number.isInteger(v) && (v as number) >= 0 && (v as number) <= 3);
const isButton = (v: unknown) => v === undefined || v === 'left' || v === 'middle' || v === 'right';
const isAct = (e: Record<string, unknown>) => e.act === undefined || (e.type === 'keyDown' && ACTS.includes(e.act as string));
const isAt = (e: Record<string, unknown>) => isNum(e.x) && isNum(e.y);
const isFiles = (v: unknown) => Array.isArray(v) && v.length <= MAX_FILES && v.every((f) => isText(f) && f.startsWith('/'));

function mouseOk(e: Record<string, unknown>): boolean {
  const pressed = isButton(e.button) && isCount(e.clickCount);
  return isAt(e) && pressed && isMods(e.modifiers);
}

function wheelOk(e: Record<string, unknown>): boolean {
  const delta = isNum(e.deltaX) && isNum(e.deltaY);
  return isAt(e) && delta && isMods(e.modifiers);
}

function filesOk(e: Record<string, unknown>): boolean {
  const phase = ['enter', 'over', 'drop', 'cancel'].includes(e.phase as string);
  return phase && isAt(e) && isFiles(e.files);
}

/** The fields each kind carries: nothing else reaches the page. */
const FIELDS: Record<string, string[]> = {
  mouse: ['type', 'x', 'y', 'button', 'clickCount', 'modifiers'],
  mouseWheel: ['type', 'x', 'y', 'deltaX', 'deltaY', 'modifiers'],
  key: ['type', 'keyCode', 'modifiers', 'act'],
  compose: ['type', 'text', 'start', 'end'],
  commit: ['type', 'text'],
  files: ['type', 'phase', 'x', 'y', 'files'],
};
const kindOf = (t: string) => (MOUSE.includes(t) ? 'mouse' : t === 'keyDown' || t === 'keyUp' || t === 'char' ? 'key' : t);

/** The event when `v` is exactly one (its own fields only, files as the shell's paths), else null. */
export function inputOf(v: unknown): WebPaintInput | null {
  if (!v || typeof v !== 'object') return null;
  const e = v as Record<string, unknown>;
  const t = e.type;
  const ok = (yes: boolean) =>
    yes ? (Object.fromEntries(FIELDS[kindOf(t as string)].filter((k) => e[k] !== undefined).map((k) => [k, e[k]])) as WebPaintInput) : null;
  if (typeof t !== 'string') return null;
  if (MOUSE.includes(t)) return ok(mouseOk(e));
  if (t === 'mouseWheel') return ok(wheelOk(e));
  if (t === 'keyDown' || t === 'keyUp' || t === 'char')
    return ok(isText(e.keyCode, 32) && e.keyCode !== '' && isMods(e.modifiers) && isAct(e));
  if (t === 'compose') return ok(isText(e.text) && Number.isInteger(e.start) && Number.isInteger(e.end));
  if (t === 'commit') return ok(isText(e.text));
  return t === 'files' ? ok(filesOk(e)) : null;
}

const DRAG_PHASE = { enter: 'dragEnter', over: 'dragOver', drop: 'drop', cancel: 'dragCancel' } as const;
const HELD = { left: 'leftButtonDown', middle: 'middleButtonDown', right: 'rightButtonDown' } as const;
/** Copy: a file dragged in is never moved. */
const COPY = 1;

type Key = Extract<WebPaintInput, { type: 'keyDown' | 'keyUp' | 'char' }>;
type Mouse = Extract<WebPaintInput, { type: 'mouseDown' | 'mouseUp' | 'mouseMove' | 'mouseEnter' | 'mouseLeave' | 'mouseWheel' }>;
type Given = Parameters<typeof devtoolsEvent>[0];

export class PageInput {
  private chain: Promise<unknown> = Promise.resolve();
  /** The buttons held down, which a move carries (a drag needs them). */
  private held = new Set<keyof typeof HELD>();
  /** A drag the page started, which the page gets back by DevTools as the mouse moves: Electron's own never drops. */
  private drag: { data: unknown; entered: boolean } | null = null;
  /** Whether a browser key waits for the page's answer: one held down repeats no faster than the page answers. */
  private asking = false;
  /** The frame that runs apart the mouse is in: a button held down keeps it in the one it went down in. */
  private over: FrameAt | null = null;
  /** The last event given, and the moves another came after before their turn, which are let go. */
  private last: WebPaintInput | null = null;
  private passed = new WeakSet<WebPaintInput>();
  private page: InputPage;
  constructor(page: InputPage) {
    this.page = page;
  }

  /** Readies the page's DevTools for the drags it starts; a failure leaves drags inside the page undone. */
  start(): Promise<void> {
    return this.step(() => this.page.command('Input.setInterceptDrags', { enabled: true }));
  }

  /** The page started a drag (Input.dragIntercepted). */
  dragged(data: unknown): void {
    this.drag = { data, entered: false };
  }

  /** The system took the mouse from the page (a menu opened over it), and with it the release of the buttons held. */
  released(): void {
    this.held.clear();
  }

  give(e: WebPaintInput): Promise<void> {
    if (e.type === 'mouseMove' && this.last?.type === 'mouseMove') this.passed.add(this.last);
    this.last = e;
    if (e.type !== 'keyDown' || !e.act) return this.step(() => this.apply(e));
    if (this.asking && e.modifiers?.includes('isAutoRepeat')) return this.chain.then(() => undefined);
    this.asking = true;
    return this.step(() => this.apply(e)).finally(() => (this.asking = false));
  }

  private step(f: () => unknown): Promise<void> {
    const next = this.chain.then(f).then(
      () => undefined,
      () => undefined, // one refused event does not stop the ones after it
    );
    this.chain = next;
    return next;
  }

  private async apply(e: WebPaintInput): Promise<void> {
    const p = this.page;
    switch (e.type) {
      case 'compose':
        return void (await p.command('Input.imeSetComposition', { text: e.text, selectionStart: e.start, selectionEnd: e.end }));
      case 'commit':
        return void (await p.command('Input.insertText', { text: e.text }));
      case 'files': {
        const data = { items: [], files: e.files, dragOperationsMask: COPY };
        const frame = await p.frameAt(e);
        const at = frame?.to(e) ?? { x: e.x, y: e.y };
        return void (await p.command('Input.dispatchDragEvent', { type: DRAG_PHASE[e.phase], ...at, data }, frame?.session));
      }
      case 'keyDown':
      case 'keyUp':
      case 'char':
        return this.key(e);
      default:
        return this.mouse(e);
    }
  }

  private async key({ act, ...e }: Key & { act?: BrowserAct }): Promise<void> {
    const p = this.page;
    if (e.type === 'keyDown') p.focus(); // the page has focus only by the first input it gets
    const send = () => (p.typesApart() ? this.keyApart(e) : p.sendInputEvent({ ...e, modifiers: e.modifiers ?? [] }));
    if (!act) return void (await send());
    if (!(await p.takes(() => void send()))) p.leftAlone(act);
  }

  /** DevTools gives a key to the frame the page's focus is in. */
  private async keyApart(e: Key): Promise<void> {
    if (e.type === 'keyDown') this.page.typedApart();
    const { method, params } = devtoolsEvent(e as Given);
    if (e.modifiers?.includes('isAutoRepeat')) params.autoRepeat = true;
    await this.page.command(method, params).catch(() => undefined); // the page's developer tools took it
  }

  private async mouse(e: Mouse): Promise<void> {
    if (e.type === 'mouseMove' && this.passed.has(e)) return;
    const p = this.page;
    if (e.type === 'mouseDown') this.drag = null; // a drag whose release never came (let go outside the canvas) is over
    if (this.drag && (e.type === 'mouseMove' || e.type === 'mouseUp')) return this.dragTo(e.type, e);
    if (e.type === 'mouseDown' || !this.held.size) await this.enter(e);
    if (e.type === 'mouseDown') this.held.add(e.button ?? 'left');
    if (e.type === 'mouseUp') this.held.delete(e.button ?? 'left');
    const mods = e.modifiers ?? [];
    const held = [...this.held].map((b) => HELD[b]);
    const crossed = e.type === 'mouseEnter' || e.type === 'mouseLeave'; // the page's own edge
    if (!this.over || crossed) {
      // Electron's offscreen view doesn't focus its renderer on a native press.
      // DevTools focuses the renderer before forwarding the press.
      if (e.type === 'mouseDown' && p.debuggerAttached()) {
        const zoom = p.zoomFactor();
        const { method, params } = devtoolsEvent({
          ...e,
          x: e.x / zoom,
          y: e.y / zoom,
          button: e.button ?? 'left',
          clickCount: e.clickCount ?? 1,
          modifiers: [...mods, ...held.map((button) => button.toLowerCase())],
        } as Given);
        return void (await p.command(method, params));
      }
      return p.sendInputEvent({ ...e, modifiers: e.type === 'mouseMove' ? [...mods, ...held] : mods });
    }
    const inFrame = { ...e, ...this.over.to(e), modifiers: [...mods, ...held.map((h) => h.toLowerCase())] };
    if ('button' in inFrame && e.type === 'mouseMove') delete inFrame.button; // the window names one for a move too: not one held
    await this.giveApart(inFrame as Given, this.over);
  }

  /** Finds the frame the mouse is in now. The one it left, and the page it went in from, are told of a move, so nothing in them stays
   * hovered. */
  private async enter(e: Mouse): Promise<void> {
    if (e.type === 'mouseEnter') return;
    const was = this.over;
    const now = e.type === 'mouseLeave' ? null : await this.page.frameAt(e);
    if (now === undefined) return; // no answer: where it was
    this.over = now;
    if (was?.session === this.over?.session) return;
    if (was) await this.giveApart({ type: 'mouseMove', x: -1, y: -1 }, was);
    if (this.over && !was) this.page.sendInputEvent({ type: 'mouseMove', x: e.x, y: e.y });
  }

  private async giveApart(e: Given, to: FrameAt): Promise<void> {
    const { method, params } = devtoolsEvent(e);
    await this.page.command(method, params, to.session).catch(() => undefined); // the frame is gone
  }

  /** The mouse moves or lets go during the page's own drag: the page gets it as drag events, and the drop ends it. A drag stays in the
   * frame it started in. */
  private async dragTo(type: 'mouseMove' | 'mouseUp', e: Point): Promise<void> {
    const drag = this.drag!;
    const over = this.over;
    const at = over?.to(e) ?? { x: e.x, y: e.y };
    const give = (phase: 'dragEnter' | 'dragOver' | 'drop') =>
      this.page.command('Input.dispatchDragEvent', { type: phase, ...at, data: drag.data }, over?.session);
    const enter = async () => {
      if (!drag.entered) await give('dragEnter');
      drag.entered = true;
    };
    if (type === 'mouseMove') {
      await enter();
      return void (await give('dragOver'));
    }
    this.drag = null;
    this.held.clear();
    try {
      await enter();
      await give('drop');
    } finally {
      const up = { type: 'mouseUp' as const, ...at, button: 'left' as const, clickCount: 1 };
      if (over) await this.giveApart(up, over);
      else this.page.sendInputEvent(up);
    }
  }
}
