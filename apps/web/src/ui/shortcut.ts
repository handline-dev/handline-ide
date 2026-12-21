// The one place the app listens for keys by the shortcut table (app-core shortcuts.ts): a key acts only through an id of it, so a key
// cannot exist without its entry, and Help and the hints read the same entry. Text-input owners (composer, editors, terminal, viewer,
// small fields) keep their own Enter and Esc; the lint rule's allowlist names them.
import { isShortcut, keyLabel, keysOf, SHORTCUTS, type ShortcutId } from '@handline/app-core/shared';
import { useContext, useEffect, useEffectEvent, useId } from 'react';
import { PaneFocused } from '#src/layout/openTab.tsx';
import { covered } from '#src/ui/layers.tsx';

export type { ShortcutId };

/** On a box whose Cmd+Enter is its own (a comment being edited): the page's Approve leaves the key to it. */
export const OWN_SEND = 'data-own-send';

type Options = {
  /** Off while false. */
  on?: boolean;
  /** Heard before a box, an editor or a terminal with the focus sees the key. */
  capture?: boolean;
  /** Keeps the key from what holds the focus too, not only from the browser. */
  stop?: boolean;
  /** Also while Settings or a modal covers the window (the palette closes itself so). */
  overCover?: boolean;
  /** A last say on this press: false lets it through untouched. */
  when?: (e: KeyboardEvent) => boolean;
};

/** Whether `t` is a text field, an editor or a terminal, which types plain keys. */
export const typing = (t: EventTarget | null) =>
  t instanceof HTMLElement && (!!t.closest('input, textarea, select, .cm-editor, .xterm') || t.isContentEditable);

/** Whether a written key has no Cmd, Ctrl or Option: a plain letter or symbol, which a text field types instead. */
export const plain = (id: ShortcutId) => [...SHORTCUTS[id].mac, ...SHORTCUTS[id].other].every((k) => !/(Meta|Ctrl|Alt)\+/.test(k));

/** Listens for keydown on the window while `on`: the registry's own listener, which every shortcut goes through. */
export function useKeydown(fn: (e: KeyboardEvent) => void, { on = true, capture = false }: { on?: boolean; capture?: boolean } = {}) {
  const heard = useEffectEvent(fn);
  useEffect(() => {
    if (!on) return;
    const down = (e: KeyboardEvent) => heard(e);
    addEventListener('keydown', down, { capture });
    return () => removeEventListener('keydown', down, { capture });
  }, [on, capture]);
}

/** Runs `run` on the shortcut's key. A window key acts only while its window has the focus; a plain key only outside a text field;
 *  none while something covers the window, unless `overCover`. */
export function useShortcut(
  id: ShortcutId | undefined,
  run: (e: KeyboardEvent) => void,
  { on = true, capture = false, stop, overCover, when }: Options = {},
) {
  const focused = useContext(PaneFocused);
  const live = on && !!id && (SHORTCUTS[id].scope !== 'window' || focused);
  useKeydown(
    (e) => {
      if (!id || !isShortcut(id, e) || (plain(id) && typing(e.target)) || (!overCover && covered())) return;
      if (when && !when(e)) return;
      e.preventDefault();
      if (stop) e.stopPropagation();
      run(e);
    },
    { on: live, capture },
  );
}

/** A button's `shortcut` prop: its key presses it while it is mounted and enabled, and only the first such button of its window. A plain
 *  letter acts only while that window holds the focus, so a key walking the town never presses a button in a window beside it.
 *  Returns the button's attributes, its tooltip among them: "Approve (A)", by `label` or the table's. */
export function useShortcutButton(id: ShortcutId | undefined, { disabled, label }: { disabled?: boolean; label?: string }) {
  const mark = useId();
  const find = () => document.querySelector<HTMLButtonElement>(`[data-shortcut-id="${CSS.escape(mark)}"]`);
  const first = () => {
    const button = find();
    const home = button?.closest('[data-window]');
    if (!button) return false;
    if (!home) return !plain(id!);
    if (plain(id!) && !home.contains(document.activeElement)) return false;
    return home.querySelector(`[data-shortcut="${CSS.escape(id!)}"]:not(:disabled)`) === button;
  };
  // A held key presses once.
  useShortcut(id, (e) => !e.repeat && find()?.click(), { on: !disabled, when: first });
  if (!id) return {};
  const [key] = keysOf(id);
  const word = label ?? SHORTCUTS[id].label;
  return { 'data-shortcut-id': mark, 'data-shortcut': id, title: key ? `${word} (${keyLabel(key)})` : word };
}
