import { panes, type Action, type Node } from '#src/layout/tree.ts';
import { sameTab } from '#src/layout/address.ts';

/** The tab a move or open puts somewhere, to find once the layout has it. */
export type Landing = { tab: string } | { opens: string };

export function landingOf(a: Action): Landing | null {
  if (a.type === 'move') return { tab: a.tab };
  // A tab made already (an agent's Web tab) is not the person's: it takes no focus.
  if (a.type === 'open') return a.id ? null : { opens: a.opens };
  return null;
}

export function paneOf(root: Node, l: Landing): string | undefined {
  return panes(root).find((p) => p.tabs.some((t) => ('tab' in l ? t.id === l.tab : sameTab(t.opens, l.opens))))?.id;
}

const inputIn = (el: HTMLElement) => el.querySelector<HTMLElement>('textarea:not([disabled]), input:not([type=hidden]):not([disabled])');

/** How long a pane that took the keys waits for its input to mount (a tab body still loading draws nothing). */
const inputWaitMs = 3000;

/** Puts the keys in pane `id`: its input (a chat's box, a terminal), else the pane itself, and its input once that mounts
 * while the keys are still on the pane. Its focus handler makes it the focused pane. */
export function focusPane(id: string) {
  requestAnimationFrame(() => {
    const el = document.querySelector<HTMLElement>(`[data-pane="${CSS.escape(id)}"]`);
    if (!el || el.contains(document.activeElement)) return;
    const input = inputIn(el);
    if (input) return input.focus({ preventScroll: true });
    el.focus({ preventScroll: true });
    const seen = new MutationObserver(() => {
      if (document.activeElement !== el) return seen.disconnect();
      const late = inputIn(el);
      if (!late) return;
      seen.disconnect();
      late.focus({ preventScroll: true });
    });
    seen.observe(el, { childList: true, subtree: true, attributes: true, attributeFilter: ['disabled'] });
    setTimeout(() => seen.disconnect(), inputWaitMs);
  });
}
