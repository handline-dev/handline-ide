// The one script every web tab's page carries, isolated from it: a texture carries no popup of a dropdown (<select>), so each one is told
// to the shell as it would open (select.ts) and set to what the window's menu picks. Not through the page's DevTools, which would need
// Runtime on, a known sign of an automated browser. A list box (multiple, or a size over 1) is drawn in the page.
import { ipcRenderer } from 'electron';
import { MAX_LABEL, MAX_OPTIONS, SELECT_CHOSEN, SELECT_OPENED } from '#src/web-paint/select.ts';

let open: HTMLSelectElement | null = null;

const dropdownOf = (el: unknown): HTMLSelectElement | null =>
  el instanceof HTMLSelectElement && !el.multiple && !(el.size > 1) && !el.disabled ? el : null;

function show(el: HTMLSelectElement): void {
  // Cut to the view and to what the window is told (selectOf), so a page cannot place the window's menu off its page or send a flood.
  const r = el.getBoundingClientRect();
  const x = Math.min(Math.max(r.left, 0), innerWidth);
  const y = Math.min(Math.max(r.top, 0), innerHeight);
  const [width, height] = [Math.min(r.width, innerWidth - x), Math.min(r.height, innerHeight - y)];
  const cut = (text: string) => text.slice(0, MAX_LABEL);
  const options = Array.from(el.options)
    .slice(0, MAX_OPTIONS)
    .map((o) => {
      const group = o.parentElement instanceof HTMLOptGroupElement ? o.parentElement : null;
      return { label: cut(o.label || o.text), disabled: o.disabled || !!group?.disabled, group: group ? cut(group.label) : '' };
    });
  open = el;
  ipcRenderer.send(SELECT_OPENED, { x, y, width, height, options, selected: el.selectedIndex });
}

/** Before the page's own listeners. */
const FIRST = { capture: true };
// Opens on a person's left press, Space or arrow key: the page's own events are not trusted and open nothing.
addEventListener(
  'mousedown',
  (e) => {
    const el = dropdownOf(e.target instanceof Element ? e.target.closest('select') : null);
    if (!e.isTrusted || !el || e.button !== 0) return;
    e.preventDefault();
    el.focus();
    show(el);
  },
  FIRST,
);
addEventListener(
  'keydown',
  (e) => {
    const el = dropdownOf(e.target);
    if (!e.isTrusted || !el || ![' ', 'ArrowDown', 'ArrowUp'].includes(e.key)) return;
    e.preventDefault();
    show(el);
  },
  FIRST,
);

// The choice of the dropdown last opened; null, closed unpicked.
ipcRenderer.on(SELECT_CHOSEN, (_e, index: number | null) => {
  const el = open;
  open = null;
  if (!el || index === null || el.selectedIndex === index) return;
  const picked = el.options.item(index);
  if (!picked || picked.disabled) return;
  el.selectedIndex = index;
  el.dispatchEvent(new Event('input', { bubbles: true }));
  el.dispatchEvent(new Event('change', { bubbles: true }));
});
