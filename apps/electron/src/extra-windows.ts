// The app's extra windows: each holds the tabs moved into it (window-tabs.ts). The shell opens them on the page's call, keeps their
// frames, sends a closed one's tabs back to the main window, and opens them again after a quit.
import path from 'node:path';
import { app, ipcMain, screen, type BrowserWindow } from 'electron';
import { createWindow } from '#src/app-window.ts';
import { CHANNELS } from '#src/bridge.ts';
import { followGestures } from '#src/history-gestures.ts';
import { tellLive } from '#src/live-window.ts';
import { noteWindowOf } from '#src/notes.ts';
import { toPage } from '#src/page-port/main.ts';
import { WindowCalls } from '#src/window-calls.ts';
import { place, type Frame } from '#src/window-state.ts';
import { MAIN, readWindows, writeWindows } from '#src/window-tabs.ts';

let serving: ExtraWindows | null = null;

/** Tells every open window's page, the main window's and the extra windows': what `tellLive` does for the main one alone. */
export function tellEvery(main: BrowserWindow | null, channel: string, ...args: unknown[]): void {
  if (!serving) return tellLive(main, channel, ...args);
  for (const page of serving.pages()) toPage(page, channel, ...args);
}

/** The window the shell's notes go to (notes.ts noteWindowOf). */
export const noteWindow = (main: BrowserWindow | null): BrowserWindow | null =>
  noteWindowOf(main, serving ? serving.windows().map(([, w]) => w) : []);

/** Every open window with its id, for a change of board. */
export const windowsOf = (main: BrowserWindow | null): [string, BrowserWindow][] =>
  serving ? serving.windows() : main && !main.isDestroyed() ? [[MAIN, main]] : [];

const sameContents = (w: BrowserWindow, contents: number) => !w.isDestroyed() && w.webContents.id === contents;
const SIZE = { width: 960, height: 720 };
const OFFSET = 40;

export type ExtraWindows = ReturnType<typeof serveWindows>;

/** `make` opens the window `id` at `frame` and loads its page; null while the app has no window to show (a background run). */
export function serveWindows(o: {
  origin: string;
  file: string;
  main: () => BrowserWindow | null;
  make: (id: string, frame: Frame) => BrowserWindow;
}) {
  const reg = readWindows(o.file);
  const open = new Map<string, BrowserWindow>();
  let quitting = false;
  app.on('before-quit', (e) => {
    quitting = true;
    setImmediate(() => (quitting = e.defaultPrevented ? false : quitting)); // a quit the person cancels is not one
  }); // a quit keeps the extra windows: they open again with their tabs

  const all = (): [string, BrowserWindow][] => {
    const main = o.main();
    return [...(main ? [[MAIN, main] as [string, BrowserWindow]] : []), ...open];
  };
  const tellAll = () => {
    for (const [id, w] of all()) if (!w.isDestroyed()) toPage(w.webContents, CHANNELS.windowView, reg.view(id));
  };
  const changed = () => {
    writeWindows(o.file, reg);
    tellAll();
  };

  const frameFor = (at: { x: number; y: number } | null): Frame => {
    const base = { ...SIZE, maximized: false, fullScreen: false };
    if (at) return { ...base, x: Math.round(at.x - 80), y: Math.round(at.y - 20) };
    const b = o.main()?.getBounds();
    return b ? { ...base, x: b.x + OFFSET, y: b.y + OFFSET } : { ...base, x: 0, y: 0 };
  };
  const fitted = (f: Frame): Frame => {
    const { bounds } = place(f, screen.getAllDisplays(), screen.getPrimaryDisplay());
    return { ...f, ...bounds };
  };

  const calls = new WindowCalls(o.origin, reg, {
    idOf: (contents) => all().find(([, w]) => sameContents(w, contents))?.[0] ?? null,
    create: (id, at) => {
      const frame = frameFor(at);
      try {
        start(id, fitted(frame));
      } catch (err) {
        reg.close(id); // a window that did not open holds no tab
        throw err;
      }
    },
    discard: (id) => {
      const w = open.get(id);
      open.delete(id);
      if (w && !w.isDestroyed()) w.destroy();
    },
    bounds: () =>
      all()
        .filter(([, w]) => !w.isDestroyed() && w.isVisible())
        .map(([id, w]) => [id, w.getBounds()]),
    changed,
    focus: (id) => {
      const w = all().find(([i]) => i === id)?.[1];
      if (w && !w.isDestroyed()) w.focus();
    },
  });

  function start(id: string, frame: Frame): void {
    const w = o.make(id, frame);
    open.set(id, w);
    const keep = () => {
      if (w.isDestroyed()) return;
      const normal = w.getNormalBounds();
      const { id: display, bounds } = screen.getDisplayMatching(normal);
      reg.setFrame(id, { ...normal, maximized: w.isMaximized(), fullScreen: w.isFullScreen(), display: { id: display, bounds } });
      writeWindows(o.file, reg);
    };
    let timer: NodeJS.Timeout | undefined;
    for (const e of ['move', 'resize', 'maximize', 'unmaximize'] as const)
      (w as NodeJS.EventEmitter).on(e, () => {
        clearTimeout(timer);
        timer = setTimeout(keep, 500);
      });
    w.on('close', () => {
      clearTimeout(timer);
      if (reg.has(id)) keep();
    });
    w.on('closed', () => {
      if (open.get(id) === w) open.delete(id);
      if (!quitting) calls.closed(id);
    });
    w.webContents.on('did-finish-load', tellAll);
    reg.setFrame(id, frame);
  }

  const handle = (channel: string, f: (e: Electron.IpcMainInvokeEvent, arg: unknown) => unknown) => ipcMain.handle(channel, f);
  handle(CHANNELS.windowView, (e) => calls.view(e));
  handle(CHANNELS.windowOpen, (e, arg) => calls.open(e, arg));
  handle(CHANNELS.windowMove, (e, arg) => calls.move(e, arg));
  handle(CHANNELS.windowDrop, (e, arg) => calls.drop(e, arg));
  handle(CHANNELS.windowForget, (e, arg) => calls.forget(e, arg));

  let restored = false;
  const started = {
    /** Opens each window the last run left, at its frame with its tabs. */
    restore: () => {
      if (restored) return;
      restored = true;
      for (const id of reg.ids()) {
        const saved = reg.frameOf(id);
        start(id, fitted(saved ?? frameFor(null)));
      }
    },
    /** Every open window with its id, the main window's too. */
    windows: (): [string, BrowserWindow][] => all(),
    /** Every open window's page, the main window's too: for what the shell tells all of them. */
    pages: () =>
      all()
        .filter(([, w]) => !w.isDestroyed())
        .map(([, w]) => w.webContents),
  };
  serving = started;
  return started;
}

/** The extra windows of this app, each made like the main window (its gestures, its page); `load` gives a window its page by its id. */
export function openExtras(o: {
  origin: string;
  main: () => BrowserWindow | null;
  webAct: Parameters<typeof followGestures>[1];
  load: (w: BrowserWindow, id: string) => Promise<void>;
  icon: string;
  background: boolean;
}): ExtraWindows {
  return serveWindows({
    origin: o.origin,
    file: path.join(app.getPath('userData'), 'windows.json'),
    main: o.main,
    make: (id, frame) => {
      const w = createWindow({ origin: o.origin, onReady: () => w.show(), frame, icon: o.icon, background: o.background });
      followGestures(w, o.webAct);
      void o.load(w, id);
      return w;
    },
  });
}
