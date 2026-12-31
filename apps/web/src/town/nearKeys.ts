// The keys of what stands beside the founder: Enter into the nearby window or a pinned one (its box, or else its list, which the arrows
// move along), Esc back to walking, P to pin, N to walk to the next one waiting for the founder.
import { chorded, isShortcut } from '@handline/app-core/shared';
import { useEffect, useEffectEvent, useRef } from 'react';
import { ASK_MS, isBoxOf } from '#src/chat/focusAsked.ts';
import { notMine, PRESSABLE } from '#src/town/founder.tsx';
import { useKeydown } from '#src/ui/shortcut.ts';
import { WINDOW } from '#src/ui/windows.ts';

/** A row of a list that Enter goes into. */
const ROW = '[data-enter-row]';
const rowsIn = (at: Element | null | undefined) => [...(at?.querySelectorAll<HTMLElement>(ROW) ?? [])].filter((r) => r.checkVisibility());

/** While `on`, Enter pressed while walking, or in the window (on nothing that takes it), puts the caret in the box of the window in `root`,
 *  or with no box, the focus on its list's first row. */
export function useEnterTypes(root: () => HTMLElement | null, on: boolean) {
  const find = useEffectEvent(root);
  useEffect(() => {
    if (!on) return;
    const down = (e: KeyboardEvent) => {
      const plain = e.key === 'Enter' && !e.isComposing && !e.shiftKey && !chorded(e);
      if (!plain || e.defaultPrevented) return;
      const at = find();
      // A tab bar's focus is on its pane, round the body that has the box.
      const around = at?.closest('[data-pane]') ?? at;
      // In the window itself, pressed to read say, walking's keys are not to be had: Enter still goes into its box.
      const inside = e.target instanceof HTMLElement && !!around?.contains(e.target) && !e.target.matches('input, textarea, select');
      if (!inside && notMine(e.target)) return;
      if (e.target instanceof Element && e.target.closest(PRESSABLE)) return;
      // With neither, at the desk, on its row's chosen page.
      const into =
        at?.querySelector<HTMLTextAreaElement>('textarea:not([disabled])') ??
        rowsIn(at)[0] ??
        at?.querySelector<HTMLElement>('[data-desk-item][aria-current]');
      if (!into) return;
      e.preventDefault();
      into.focus();
    };
    window.addEventListener('keydown', down);
    return () => window.removeEventListener('keydown', down);
  }, [on]);
}

/** While `on`, the keys in the box or on a list's row of the window in `root`: Esc gives them back to walking, before the box hears it (here
 *  it never stops the agent at work, which its stop button does, or shuts the window), and the arrows move along the rows. */
export function useEscapeWalks(root: () => HTMLElement | null, on: boolean) {
  const find = useEffectEvent(root);
  useEffect(() => {
    if (!on) return;
    // Found as the key comes: a tab bar's body is drawn anew as its window splits or joins.
    const down = (e: KeyboardEvent) => {
      const t = e.target;
      const at = find();
      if (e.isComposing || !(t instanceof HTMLElement) || !at?.contains(t)) return;
      const row = t.matches(ROW);
      const by = e.key === 'ArrowDown' ? 1 : e.key === 'ArrowUp' ? -1 : 0;
      if (row && by && !chorded(e)) {
        const rows = rowsIn(at);
        e.preventDefault();
        e.stopPropagation();
        return rows[rows.indexOf(t) + by]?.focus();
      }
      if (e.key !== 'Escape' || !(row || t instanceof HTMLTextAreaElement || t.matches('[data-desk-item]'))) return;
      e.preventDefault();
      e.stopPropagation();
      t.blur();
    };
    document.addEventListener('keydown', down, { capture: true });
    return () => document.removeEventListener('keydown', down, { capture: true });
  }, [on]);
}

/** `agent`'s chat just opened by a click has the caret in its box: Esc there goes back to walking, till the caret has left it once. */
export function escapeWalksNext(agent: string) {
  const took = (e: FocusEvent) => {
    const box = e.target;
    if (!(box instanceof HTMLTextAreaElement) || !isBoxOf(agent, box)) return;
    end();
    const down = (k: KeyboardEvent) => {
      if (k.key !== 'Escape' || k.isComposing) return;
      k.preventDefault();
      k.stopPropagation();
      box.blur();
    };
    // Another app taking the front blurs it too, with the caret still in it.
    const left = () => {
      if (document.activeElement === box) return;
      box.removeEventListener('keydown', down);
      box.removeEventListener('blur', left);
    };
    box.addEventListener('keydown', down);
    box.addEventListener('blur', left);
  };
  const end = () => {
    clearTimeout(late);
    document.removeEventListener('focusin', took);
  };
  const late = setTimeout(end, ASK_MS);
  document.addEventListener('focusin', took);
}

/** What takes Left and Right for itself. */
const OWN_ARROWS = 'input, textarea, select, [contenteditable], [role=slider], [role=separator], [role=radiogroup], [role=tablist]';
const ITEM = '[data-desk-item]';
/** How long a new page is waited for before the focus stays on the row. */
const PAGE_MS = 2000;

/** Puts the focus on the first row under `at` that is not in `old`, once it is drawn, unless the focus has left `item` by then. */
function toFirstRow(at: Element, item: HTMLElement, old: ReadonlySet<Element>): () => void {
  const look = () => {
    const row = rowsIn(at).find((r) => !old.has(r));
    if (!row) return;
    if (document.activeElement === item) row.focus();
    end();
  };
  const drawn = new MutationObserver(look);
  const end = () => {
    drawn.disconnect();
    clearTimeout(late);
  };
  const late = setTimeout(end, PAGE_MS);
  drawn.observe(at, { childList: true, subtree: true });
  return end;
}

/** The arrows in the window that holds the desk's row, which the ref goes on: Left and Right go along the row, `step` choosing the
 *  page that far on and saying which, the focus on its first row or, with none, on its item; Down from an item goes into the list. */
export function useAlong(step: (by: number) => string | null) {
  const row = useRef<HTMLDivElement>(null);
  const go = useEffectEvent(step);
  useEffect(() => {
    // The whole window or tab bar: a press on a page's words leaves the focus on it.
    const at = row.current?.closest<HTMLElement>(`[data-pane], [${WINDOW}]`);
    if (!at) return;
    let stop = () => {};
    const down = (e: KeyboardEvent) => {
      const t = e.target;
      if (e.isComposing || chorded(e) || !(t instanceof HTMLElement) || t.closest(OWN_ARROWS)) return;
      const by = e.key === 'ArrowRight' ? 1 : e.key === 'ArrowLeft' ? -1 : 0;
      const first = e.key === 'ArrowDown' && t.matches(ITEM) ? rowsIn(at)[0] : undefined;
      if (!by && !first) return;
      e.preventDefault();
      e.stopPropagation();
      if (first) return first.focus();
      const old = new Set(rowsIn(at));
      const page = go(by);
      const item = page && row.current?.querySelector<HTMLElement>(`[data-desk-item="${page}"]`);
      if (!item) return;
      stop();
      item.focus();
      stop = toFirstRow(at, item, old);
    };
    at.addEventListener('keydown', down, { capture: true });
    return () => {
      stop();
      at.removeEventListener('keydown', down, { capture: true });
    };
  }, []);
  return row;
}

/** While `on`, the town's plain key `id` pressed while walking runs `run`. */
export function useWalkKey(id: 'town.pin' | 'town.next', run: () => void, on = true) {
  useKeydown(
    (e) => {
      if (e.repeat || chorded(e) || !isShortcut(id, e) || notMine(e.target)) return;
      e.preventDefault();
      // As walking does: what was pressed before keeps no hold on Enter.
      if (e.target instanceof HTMLElement && e.target.matches(PRESSABLE)) e.target.blur();
      run();
    },
    { on },
  );
}
