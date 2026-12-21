// A page's dropdowns (<select>) as the shell takes them: what the script in the page (select-preload.ts) says of the one it would open,
// read by allowlist, and the choice sent back to it.
import type { WebPaintNotice } from '#src/web-paint/types.ts';

/** The channels between the page's script and the shell. */
export const SELECT_OPENED = 'handline:select-opened';
export const SELECT_CHOSEN = 'handline:select-chosen';

/** What of a dropdown is told, at most. */
export const MAX_OPTIONS = 2000;
export const MAX_LABEL = 500;

type SelectNotice = Extract<WebPaintNotice, { kind: 'select' }>;

const text = (v: unknown) => (typeof v === 'string' ? v.slice(0, MAX_LABEL) : '');
const num = (v: unknown) => (typeof v === 'number' && Number.isFinite(v) ? v : 0);

/** The dropdown the page says, as the window is told it; null for anything malformed. */
export function selectOf(tab: string, said: unknown): SelectNotice | null {
  const v = said as Record<string, unknown> | null | undefined;
  if (!v || !Array.isArray(v.options)) return null;
  const options = (v.options as Record<string, unknown>[]).slice(0, MAX_OPTIONS).map((o) => ({
    label: text(o?.label),
    disabled: o?.disabled === true,
    group: text(o?.group),
  }));
  const box = { x: num(v.x), y: num(v.y), width: num(v.width), height: num(v.height) };
  return { kind: 'select', tab, box, options, selected: Number.isInteger(v.selected) ? (v.selected as number) : -1 };
}

/** The part of a page (Electron's WebContents) this needs. */
export interface SelectPage {
  readonly mainFrame: unknown;
  readonly ipc: { on(channel: string, heard: (e: { senderFrame: unknown }, said: unknown) => void): unknown };
  getZoomFactor(): number;
}

/** Tells each dropdown that opens in `tab`'s page, its box where the window draws it: the script measures in the page's CSS pixels, and
 *  the window draws the page at its zoom. Only the page's top frame is heard. */
export function followSelects(tab: string, page: SelectPage, tell: (n: SelectNotice) => void): void {
  page.ipc.on(SELECT_OPENED, (e, said) => {
    const n = e.senderFrame === page.mainFrame ? selectOf(tab, said) : null;
    if (!n) return;
    const zoom = page.getZoomFactor();
    const { x, y, width, height } = n.box;
    tell({ ...n, box: { x: x * zoom, y: y * zoom, width: width * zoom, height: height * zoom } });
  });
}
