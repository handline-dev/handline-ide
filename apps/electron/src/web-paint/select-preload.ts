// The one script every web tab's page carries, in each of its frames and isolated from them: a texture carries no popup of a dropdown
// (<select>), so each is told to the shell (select.ts) and set to what the window's menu picks. Not through the page's DevTools, which
// would need Runtime on, a known sign of an automated browser. A list box (multiple, or a size over 1) is drawn in the page.
import { ipcRenderer } from 'electron';
import { MAX_LABEL, MAX_OPTIONS, SELECT_CHOSEN, SELECT_OPENED, SELECT_PLACE, SELECT_PLACED } from '#src/web-paint/select.ts';

let open: HTMLSelectElement | null = null;

const dropdownOf = (el: unknown): HTMLSelectElement | null =>
  el instanceof HTMLSelectElement && !el.multiple && !(el.size > 1) && !el.disabled ? el : null;

type Box = { x: number; y: number; width: number; height: number };

/** The part of the box in the view. */
function inView(box: Box): Box {
  const x = Math.min(Math.max(box.x, 0), innerWidth);
  const y = Math.min(Math.max(box.y, 0), innerHeight);
  return { x, y, width: Math.min(box.width, innerWidth - x), height: Math.min(box.height, innerHeight - y) };
}

function show(el: HTMLSelectElement): void {
  // Cut to the view and to what the window is told (selectOf), so a page cannot place the window's menu off its page or send a flood.
  const box = inView(el.getBoundingClientRect());
  const cut = (text: string) => text.slice(0, MAX_LABEL);
  const options = Array.from(el.options)
    .slice(0, MAX_OPTIONS)
    .map((o) => {
      const group = o.parentElement instanceof HTMLOptGroupElement ? o.parentElement : null;
      return { label: cut(o.label || o.text), disabled: o.disabled || !!group?.disabled, group: group ? cut(group.label) : '' };
    });
  open = el;
  ipcRenderer.send(SELECT_OPENED, { ...box, options, selected: el.selectedIndex });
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

// A box in the frame with the focus, which is the one its dropdown opened in, as this one draws it: past its border and scale.
ipcRenderer.on(SELECT_PLACE, (_e, box: Box) => {
  let el = document.activeElement;
  while (el?.shadowRoot?.activeElement) el = el.shadowRoot.activeElement;
  if (!(el instanceof HTMLElement && /^i?frame$/i.test(el.tagName))) return;
  const [r, css] = [el.getBoundingClientRect(), getComputedStyle(el)];
  const [across, down] = [r.width / el.offsetWidth, r.height / el.offsetHeight];
  const x = r.left + (el.clientLeft + parseFloat(css.paddingLeft) + box.x) * across;
  const y = r.top + (el.clientTop + parseFloat(css.paddingTop) + box.y) * down;
  ipcRenderer.send(SELECT_PLACED, inView({ x, y, width: box.width * across, height: box.height * down }));
});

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
