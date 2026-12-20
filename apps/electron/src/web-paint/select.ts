// A page's dropdowns (<select>): a texture carries no popup, so a script in an isolated world of the page's top frame takes each one
// as it would open, says its box and choices through a DevTools binding, and sets the choice the window's menu picks, with the input
// and change events a person's pick fires. A list box (multiple, or a size over 1) is drawn in the page and needs none of this.
import type { WebPaintNotice } from '#src/web-paint/types.ts';

/** The isolated world the script runs in, and the binding it speaks through. */
export const WORLD = 'handline-select';
export const BINDING = 'handlineSelect';

const MAX_OPTIONS = 2000;
const MAX_LABEL = 500;

/** Opens on a person's left press, Space or arrow key (the page's own events open nothing). */
export const SELECT_SCRIPT = `(() => {
  if (window !== top || globalThis.handlineChoose) return;
  const send = globalThis.${BINDING};
  let open = null;
  const dropdown = (el) => el instanceof HTMLSelectElement && !el.multiple && !(el.size > 1) && !el.disabled;
  const show = (el) => {
    // Cut to the view and to what the window is told (selectOf), so a page cannot place the window's menu off its page or send a flood.
    const r = el.getBoundingClientRect();
    const x = Math.min(Math.max(r.left, 0), innerWidth);
    const y = Math.min(Math.max(r.top, 0), innerHeight);
    const width = Math.min(r.width, innerWidth - x);
    const height = Math.min(r.height, innerHeight - y);
    open = el;
    const options = [...el.options].slice(0, ${MAX_OPTIONS}).map((o) => {
      const g = o.parentElement instanceof HTMLOptGroupElement ? o.parentElement : null;
      const cut = (t) => String(t).slice(0, ${MAX_LABEL});
      return { label: cut(o.label || o.text), disabled: o.disabled || !!g?.disabled, group: g ? cut(g.label) : '' };
    });
    send(JSON.stringify({ x, y, width, height, options, selected: el.selectedIndex }));
  };
  addEventListener('mousedown', (e) => {
    const el = e.target instanceof Element ? e.target.closest('select') : null;
    if (!e.isTrusted || !el || !dropdown(el) || e.button !== 0) return;
    e.preventDefault();
    el.focus();
    show(el);
  }, true);
  addEventListener('keydown', (e) => {
    const el = e.target;
    const arrow = e.key === 'ArrowDown' || e.key === 'ArrowUp';
    if (!e.isTrusted || !dropdown(el) || !(e.key === ' ' || arrow)) return;
    e.preventDefault();
    show(el);
  }, true);
  globalThis.handlineChoose = (i) => {
    const el = open;
    open = null;
    if (!el || i === null || i >= el.options.length || el.options[i].disabled || el.selectedIndex === i) return;
    el.selectedIndex = i;
    el.dispatchEvent(new Event('input', { bubbles: true }));
    el.dispatchEvent(new Event('change', { bubbles: true }));
  };
})()`;

const num = (v: unknown) => (typeof v === 'number' && Number.isFinite(v) ? v : 0);

/** The dropdown the binding's payload says, as the window is told it; null for anything malformed. */
export function selectOf(tab: string, payload: unknown): Extract<WebPaintNotice, { kind: 'select' }> | null {
  let v: Record<string, unknown>;
  try {
    v = JSON.parse(String(payload)) as Record<string, unknown>;
  } catch {
    return null;
  }
  if (!v || !Array.isArray(v.options)) return null;
  const options = (v.options as Record<string, unknown>[]).slice(0, MAX_OPTIONS).map((o) => ({
    label: String(o?.label ?? '').slice(0, MAX_LABEL),
    disabled: o?.disabled === true,
    group: String(o?.group ?? '').slice(0, MAX_LABEL),
  }));
  const box = { x: num(v.x), y: num(v.y), width: num(v.width), height: num(v.height) };
  return { kind: 'select', tab, box, options, selected: Number.isInteger(v.selected) ? (v.selected as number) : -1 };
}

/** The part of a page's debugger this needs. */
export interface SelectDebugger {
  sendCommand(method: string, params?: object): Promise<unknown>;
}

/** Readies the page's dropdowns; a refusal leaves them unopened. Not awaited before the first load starts: Page.enable, awaited then,
 * waits on a renderer the page does not have yet. */
export async function takeSelects(dbg: SelectDebugger): Promise<void> {
  await dbg.sendCommand('Runtime.enable'); // a binding is called only in a world Runtime follows
  await dbg.sendCommand('Runtime.addBinding', { name: BINDING, executionContextName: WORLD });
  await dbg.sendCommand('Page.addScriptToEvaluateOnNewDocument', { source: SELECT_SCRIPT, worldName: WORLD, runImmediately: true });
}

/** Sets the choice of the dropdown last opened in the world `context` (null: closed unpicked). */
export function choose(dbg: SelectDebugger, context: number, index: number | null): Promise<unknown> {
  return dbg.sendCommand('Runtime.evaluate', { expression: `globalThis.handlineChoose(${JSON.stringify(index)})`, contextId: context });
}
