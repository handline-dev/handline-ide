// A page's dropdowns (<select>) as the shell takes them: what the script in the page (select-preload.ts) says of the one it would open,
// read by allowlist, and the choice sent back to it. One in a frame is placed by the frames around it, each in its own view, up to the
// page's: only the frame around another knows where that one is drawn.
import type { WebPaintNotice } from '#src/web-paint/types.ts';

/** The channels between the script in a frame and the shell. */
export const SELECT_OPENED = 'handline:select-opened';
export const SELECT_CHOSEN = 'handline:select-chosen';
/** A box in the frame with the focus inside this one, to place in this one's view; and that box placed. */
export const SELECT_PLACE = 'handline:select-place';
export const SELECT_PLACED = 'handline:select-placed';

/** What of a dropdown is told, at most. */
export const MAX_OPTIONS = 2000;
export const MAX_LABEL = 500;

type SelectNotice = Extract<WebPaintNotice, { kind: 'select' }>;
type Box = SelectNotice['box'];

const text = (v: unknown) => (typeof v === 'string' ? v.slice(0, MAX_LABEL) : '');
const num = (v: unknown) => (typeof v === 'number' && Number.isFinite(v) ? v : 0);

function boxOf(said: unknown): Box {
  const v = (said ?? {}) as Record<string, unknown>;
  return { x: num(v.x), y: num(v.y), width: num(v.width), height: num(v.height) };
}

/** The dropdown the page says, as the window is told it; null for anything malformed. */
export function selectOf(tab: string, said: unknown): SelectNotice | null {
  const v = said as Record<string, unknown> | null | undefined;
  if (!v || !Array.isArray(v.options)) return null;
  const options = (v.options as Record<string, unknown>[]).slice(0, MAX_OPTIONS).map((o) => ({
    label: text(o?.label),
    disabled: o?.disabled === true,
    group: text(o?.group),
  }));
  return { kind: 'select', tab, box: boxOf(v), options, selected: Number.isInteger(v.selected) ? (v.selected as number) : -1 };
}

/** The part of a frame (Electron's WebFrameMain) this needs. */
export interface SelectFrame {
  readonly parent: SelectFrame | null;
  isDestroyed(): boolean;
  send(channel: string, said: unknown): void;
}
/** The part of a page (Electron's WebContents) this needs. */
export interface SelectPage {
  readonly ipc: { on(channel: string, heard: (e: { senderFrame: SelectFrame | null }, said: unknown) => void): unknown };
  getZoomFactor(): number;
}

/** Tells each dropdown that opens in `tab`'s page, its box where the window draws it: the script measures in the page's CSS pixels, and
 *  the window draws the page at its zoom. Gives what sends the choice of the last one told back to its frame. */
export function followSelects(tab: string, page: SelectPage, tell: (n: SelectNotice) => void): (index: number | null) => void {
  /** The dropdown being placed, and the frame asked to. */
  let placing: { from: SelectFrame; notice: SelectNotice; asked: SelectFrame | null } | null = null;
  let told: SelectFrame | null = null;
  const place = (box: Box, frame: SelectFrame) => {
    const { from, notice } = placing!;
    if (frame.parent) {
      placing!.asked = frame.parent;
      return frame.parent.send(SELECT_PLACE, box);
    }
    placing = null;
    told = from;
    const zoom = page.getZoomFactor();
    tell({ ...notice, box: { x: box.x * zoom, y: box.y * zoom, width: box.width * zoom, height: box.height * zoom } });
  };
  page.ipc.on(SELECT_OPENED, ({ senderFrame: from }, said) => {
    const notice = from && selectOf(tab, said);
    if (!notice) return;
    placing = { from, notice, asked: null };
    place(notice.box, from);
  });
  page.ipc.on(SELECT_PLACED, ({ senderFrame }, said) => {
    if (senderFrame && placing?.asked === senderFrame) place(boxOf(said), senderFrame);
  });
  return (index) => {
    if (told && !told.isDestroyed()) told.send(SELECT_CHOSEN, index);
    told = null;
  };
}
