// The window's input for a web tab's offscreen page. Mouse, wheel and keys go by sendInputEvent; what that cannot do goes through the
// page's DevTools: an input method's composition (Korean), a drag inside the page and files dragged in from Finder. Every event waits
// for the one before, so a composition and the key after it arrive in order.
import type { BrowserAct, PageInputEvent } from '#src/web-paint/types.ts';

/** An input event as main gets it: a file drag carries paths (api.ts turns the page's Files into them). */
export type WebPaintInput =
  Exclude<PageInputEvent, { type: 'files' }> | (Omit<Extract<PageInputEvent, { type: 'files' }>, 'files'> & { files: string[] });

/** The part of an offscreen page's webContents this needs; `command` is its debugger's sendCommand. */
export interface InputPage {
  sendInputEvent(e: Record<string, unknown>): void;
  focus(): void;
  command(method: string, params?: Record<string, unknown>): Promise<unknown>;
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

export class PageInput {
  private chain: Promise<unknown> = Promise.resolve();
  /** The buttons held down, which a move carries (a drag needs them). */
  private held = new Set<keyof typeof HELD>();
  /** A drag the page started, which the page gets back by DevTools as the mouse moves: Electron's own never drops. */
  private drag: { data: unknown; entered: boolean } | null = null;
  /** Whether a browser key waits for the page's answer: one held down repeats no faster than the page answers. */
  private asking = false;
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

  give(e: WebPaintInput): Promise<void> {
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
        return void (await p.command('Input.dispatchDragEvent', { type: DRAG_PHASE[e.phase], x: e.x, y: e.y, data }));
      }
    }
    if (e.type === 'mouseDown') this.drag = null; // a drag whose release never came (let go outside the canvas) is over
    if (this.drag && (e.type === 'mouseMove' || e.type === 'mouseUp')) return this.dragTo(e.type, e);
    if (e.type === 'mouseDown' || e.type === 'keyDown') p.focus(); // the page has focus only by the first input it gets
    if (e.type === 'mouseDown') this.held.add(e.button ?? 'left');
    if (e.type === 'mouseUp') this.held.delete(e.button ?? 'left');
    if (e.type === 'keyDown' && e.act) {
      const { act, ...key } = e;
      if (!(await p.takes(() => p.sendInputEvent({ ...key, modifiers: key.modifiers ?? [] })))) p.leftAlone(act);
      return;
    }
    const mods = e.modifiers ?? [];
    const held = e.type === 'mouseMove' ? [...this.held].map((b) => HELD[b]) : [];
    p.sendInputEvent({ ...e, modifiers: [...mods, ...held] });
  }

  /** The mouse moves or lets go during the page's own drag: the page gets it as drag events, and the drop ends it. */
  private async dragTo(type: 'mouseMove' | 'mouseUp', e: { x: number; y: number }): Promise<void> {
    const drag = this.drag!;
    const at = { x: e.x, y: e.y, data: drag.data };
    const enter = async () => {
      if (!drag.entered) await this.page.command('Input.dispatchDragEvent', { type: 'dragEnter', ...at });
      drag.entered = true;
    };
    if (type === 'mouseMove') {
      await enter();
      return void (await this.page.command('Input.dispatchDragEvent', { type: 'dragOver', ...at }));
    }
    this.drag = null;
    this.held.clear();
    try {
      await enter();
      await this.page.command('Input.dispatchDragEvent', { type: 'drop', ...at });
    } finally {
      this.page.sendInputEvent({ type: 'mouseUp', x: e.x, y: e.y, button: 'left', clickCount: 1 });
    }
  }
}
