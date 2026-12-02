import { panes, type Action, type Node } from '#src/layout/tree.ts';

/** The tab a move or open puts somewhere, to find once the layout has it. */
export type Landing = { tab: string } | { opens: string };

export function landingOf(a: Action): Landing | null {
  if (a.type === 'move') return { tab: a.tab };
  // A tab made already (an agent's Web tab) is not the person's: it takes no focus.
  if (a.type === 'open') return a.id ? null : { opens: a.opens };
  return null;
}

export function paneOf(root: Node, l: Landing): string | undefined {
  return panes(root).find((p) => p.tabs.some((t) => ('tab' in l ? t.id === l.tab : t.opens === l.opens)))?.id;
}

/** Puts the keys in pane `id`: its input (a chat's box, a terminal), else the pane itself. Its focus handler makes it the focused pane. */
export function focusPane(id: string) {
  requestAnimationFrame(() => {
    const el = document.querySelector<HTMLElement>(`[data-pane="${CSS.escape(id)}"]`);
    if (!el || el.contains(document.activeElement)) return;
    const input = el.querySelector<HTMLElement>('textarea:not([disabled]), input:not([type=hidden]):not([disabled])');
    (input ?? el).focus({ preventScroll: true });
  });
}
