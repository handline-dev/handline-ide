// What holding Cmd shows (ui/keyHints.ts): a key inside a control of the focused window, the keys with no control at its foot, and the
// other windows' numbers on their tab rows.
import { keyLabel, keysOf, SHORTCUTS, type ShortcutId } from '@handline/app-core/shared';
import { useContext, useLayoutEffect, useRef, useState } from 'react';
import { PaneFocused } from '#src/layout/openTab.tsx';
import { useHintsHome, useHintsTyping, useKeyHints } from '#src/ui/keyHints.ts';
import { plain, typing } from '#src/ui/shortcut.ts';
import { keyWindow, numberOf, WINDOW } from '#src/ui/windows.ts';

const CAP = 'rounded-sm px-1 font-sans text-xs font-medium';

function Cap({ text, faint, className = '' }: { text: string; faint?: boolean; className?: string }) {
  return <kbd className={`${CAP} bg-current/15 ${faint ? 'opacity-40' : ''} ${className}`}>{text}</kbd>;
}

/** A control's key while Cmd is held in its window; faint while a text field has the focus and the key is a plain letter. */
export function KeyCap({ id, className }: { id: ShortcutId; className?: string }) {
  const held = useKeyHints();
  const typed = useHintsTyping();
  const away = useHintsHome();
  const here = useContext(PaneFocused);
  const first = keysOf(id)[0];
  if (!held || !here || away || !first) return null;
  return <Cap text={keyLabel(first)} faint={plain(id) && typed} className={className} />;
}

/** Marks a key a window has with no control of its own to show it on: its foot line lists it. */
export const FootKey = ({ id }: { id: ShortcutId }) => <span hidden data-foot-key={id} />;

const ALWAYS: ShortcutId[] = ['window.right'];

/** The keys in the focused window's tab row while Cmd is held: its keys that have no control, and Esc while a text field has the
 *  focus. */
export function KeyFoot({ className = '' }: { className?: string }) {
  const held = useKeyHints();
  const away = useHintsHome();
  const here = useContext(PaneFocused);
  const shown = held && here && !away;
  const line = useRef<HTMLDivElement>(null);
  const [keys, setKeys] = useState<{ ids: ShortcutId[]; esc: boolean }>({ ids: [], esc: false });
  useLayoutEffect(() => {
    const home = line.current?.closest(`[${WINDOW}]`);
    if (!shown || !home) return;
    const marked = [...home.querySelectorAll<HTMLElement>('[data-foot-key]')].map((el) => el.dataset.footKey as ShortcutId);
    const active = document.activeElement;
    setKeys({ ids: [...new Set([...marked, ...ALWAYS])], esc: typing(active) && home.contains(active) });
  }, [shown]);
  if (!shown) return null;
  return (
    <div ref={line} className={`flex min-w-0 items-center gap-3 overflow-hidden px-2 text-xs whitespace-nowrap text-muted ${className}`}>
      {keys.ids.map((id) => {
        const first = keysOf(id)[0];
        return (
          first && (
            <span key={id} className="flex items-center gap-1.5">
              <Cap text={keyLabel(first)} className="text-fg" />
              {SHORTCUTS[id].label}
            </span>
          )
        );
      })}
      {keys.esc && (
        <span className="flex items-center gap-1.5">
          <Cap text="Esc" className="text-fg" />
          Leave the box
        </span>
      )}
    </div>
  );
}

/** A window's number at the end of its tab row while Cmd is held, on every window but the one with the keys. */
export function WindowNumber() {
  const shown = useKeyHints();
  const at = useRef<HTMLSpanElement>(null);
  const [n, setN] = useState(-1);
  useLayoutEffect(() => {
    const home = at.current?.closest<HTMLElement>(`[${WINDOW}]`);
    setN(shown && home && home !== keyWindow() ? numberOf(home) : -1);
  }, [shown]);
  const first = n >= 0 && n <= 9 ? keysOf(`window.${n as 0}`)[0] : undefined;
  return <span ref={at}>{first && <Cap text={keyLabel(first)} className="text-muted" />}</span>;
}
