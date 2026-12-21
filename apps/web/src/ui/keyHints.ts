// Holding Cmd (Ctrl off a Mac) for a moment shows the keys: on the focused window's controls and on the other windows. Option added on a
// Mac leaves the keys pressed with both, the other windows'. Letting go of Cmd, any other key, a press or leaving the app hides them.
import { useSyncExternalStore } from 'react';
import { MAC } from '#src/ui/keys.ts';
import { covered } from '#src/ui/layers.tsx';
import { HOME, WINDOW } from '#src/ui/windows.ts';

const HOLD_MS = 500;
const MOD = MAC ? 'Meta' : 'Control';

/** What is held while the keys are shown: Cmd alone, or Option-Cmd. */
type Held = 'mod' | 'both';

let shown: Held | null = null;
let home = false;
let timer: ReturnType<typeof setTimeout> | undefined;
const heard = new Set<() => void>();

const show = (held: Held | null) => {
  clearTimeout(timer);
  if (shown === held) return;
  shown = held;
  home = !!held && !!document.activeElement?.closest(`[${WINDOW}="${HOME}"]`);
  for (const f of heard) f();
};
const hide = () => show(null);
/** The hold these modifiers make, null for any other. */
const holdOf = (e: KeyboardEvent): Held | null => {
  if (e.shiftKey || !(MAC ? e.metaKey && !e.ctrlKey : e.ctrlKey && !e.metaKey)) return null;
  if (!e.altKey) return 'mod';
  return MAC ? 'both' : null;
};
const change = (e: KeyboardEvent) => {
  // Off a Mac a held Ctrl repeats: the hold goes on.
  if (e.key === MOD && e.repeat) return;
  const held = e.key === MOD || e.key === 'Alt' ? holdOf(e) : null;
  if (!held || shown) return show(held);
  clearTimeout(timer);
  timer = setTimeout(() => show(covered() ? null : held), HOLD_MS);
};

function subscribe(f: () => void) {
  if (!heard.size) {
    addEventListener('keydown', change, { capture: true });
    addEventListener('keyup', change, { capture: true });
    addEventListener('pointerdown', hide, { capture: true });
    addEventListener('blur', hide);
  }
  heard.add(f);
  return () => {
    heard.delete(f);
    if (heard.size) return;
    hide();
    removeEventListener('keydown', change, { capture: true });
    removeEventListener('keyup', change, { capture: true });
    removeEventListener('pointerdown', hide, { capture: true });
    removeEventListener('blur', hide);
  };
}

/** What is held while the keys are shown, null while they are not. */
export const useKeyHints = () => useSyncExternalStore(subscribe, () => shown);
/** Whether they are shown while the sidebar or the town's picture has the keys: no pane's keys act then. */
export const useHintsHome = () => useSyncExternalStore(subscribe, () => home);
