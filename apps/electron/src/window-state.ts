// What the window keeps across any restart (a quit, a crash, the follow-main relaunch): the screen it showed (route.txt, the page's
// hash) and its frame (window.json). The files are in userData; a missing or unreadable one is the default.
import fs from 'node:fs';
import path from 'node:path';

export type Rect = { x: number; y: number; width: number; height: number };
/** The window's normal bounds and state, with the display it was on (absent in a file an older build wrote). */
export type Frame = Rect & { maximized: boolean; fullScreen: boolean; display?: { id: number; bounds: Rect } };

/** The saved hash, or '' when there is none or it is not a hash route. */
export function readRoute(file: string): string {
  try {
    const h = fs.readFileSync(file, 'utf8');
    return /^#\/\S*$/.test(h) && h.length < 2048 ? h : '';
  } catch {
    return '';
  }
}

export function writeRoute(file: string, hash: string): void {
  try {
    fs.mkdirSync(path.dirname(file), { recursive: true });
    fs.writeFileSync(file, hash);
  } catch {
    /* a window that cannot keep its place still works */
  }
}

const num = (v: unknown): v is number => typeof v === 'number' && Number.isFinite(v);

const isRect = (r: Partial<Rect> | undefined): r is Rect => !!r && [r.x, r.y, r.width, r.height].every(num);

/** A frame from parsed JSON, or null when it is not a usable one. */
export function frameOf(raw: unknown): Frame | null {
  const f = (raw ?? {}) as Partial<Frame>;
  const rect = isRect(f) ? f : null;
  if (!rect || rect.width < 200 || rect.height < 200) return null;
  const frame: Frame = {
    x: rect.x,
    y: rect.y,
    width: rect.width,
    height: rect.height,
    maximized: f.maximized === true,
    fullScreen: f.fullScreen === true,
  };
  const d = f.display;
  if (d && num(d.id) && isRect(d.bounds))
    frame.display = { id: d.id, bounds: { x: d.bounds.x, y: d.bounds.y, width: d.bounds.width, height: d.bounds.height } };
  return frame;
}

export function readFrame(file: string): Frame | null {
  try {
    const text = fs.readFileSync(file, 'utf8');
    return frameOf(JSON.parse(text));
  } catch {
    return null;
  }
}

export function writeFrame(file: string, f: Frame): void {
  try {
    fs.mkdirSync(path.dirname(file), { recursive: true });
    fs.writeFileSync(file, JSON.stringify(f));
  } catch {
    /* as writeRoute */
  }
}

export type Display = { id: number; bounds: Rect; workArea: Rect };
export type Placed = { bounds: Rect; display: Display };

const overlap = (a: Rect, b: Rect) =>
  Math.max(0, Math.min(a.x + a.width, b.x + b.width) - Math.max(a.x, b.x)) *
  Math.max(0, Math.min(a.y + a.height, b.y + b.height) - Math.max(a.y, b.y));
const same = (a: Rect, b: Rect) => a.x === b.x && a.y === b.y && a.width === b.width && a.height === b.height;

function fit(r: Rect, area: Rect): Rect {
  const width = Math.min(r.width, area.width);
  const height = Math.min(r.height, area.height);
  const x = Math.min(Math.max(r.x, area.x), area.x + area.width - width);
  const y = Math.min(Math.max(r.y, area.y), area.y + area.height - height);
  return { x, y, width, height };
}

/** Where the window opens: on the display it was saved on (found by id, else by its exact bounds, or for a file with no display by the
 *  largest overlap), moved as that display moved and fitted inside its work area; with no such display, centred on the primary one. */
export function place(saved: Frame | null, displays: Display[], primary: Display): Placed {
  let target: Display | undefined;
  if (saved?.display) {
    const was = saved.display;
    target = displays.find((d) => d.id === was.id) ?? displays.find((d) => same(d.bounds, was.bounds));
  } else if (saved) {
    const best = displays.reduce<{ d?: Display; a: number }>(
      (m, d) => {
        const a = overlap(saved, d.bounds);
        return a > m.a ? { d, a } : m;
      },
      { a: 0 },
    );
    target = best.d;
  }
  if (saved && target) {
    const origin = saved.display?.bounds ?? target.bounds;
    const moved = {
      x: saved.x + target.bounds.x - origin.x,
      y: saved.y + target.bounds.y - origin.y,
      width: saved.width,
      height: saved.height,
    };
    return { bounds: fit(moved, target.workArea), display: target };
  }
  const area = primary.workArea;
  const width = Math.min(saved?.width ?? 1280, area.width);
  const height = Math.min(saved?.height ?? 860, area.height);
  const x = area.x + Math.round((area.width - width) / 2);
  const y = area.y + Math.round((area.height - height) / 2);
  return { bounds: { x, y, width, height }, display: primary };
}
