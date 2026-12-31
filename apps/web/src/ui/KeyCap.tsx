// What holding Cmd shows (ui/keyHints.ts): only keys pressed together with it, and only while they do something. A key sits over the
// control it presses, taking no room of its own; each other window says the key that goes to it. A button's plain letter is in its tooltip.
import { keyLabel, keysOf, type ShortcutId } from '@handline/app-core/shared';
import { useContext, useLayoutEffect, useRef, useState } from 'react';
import { PaneFocused } from '#src/layout/openTab.tsx';
import { useHintsHome, useKeyHints } from '#src/ui/keyHints.ts';
import { keyWindow, numberOf, WINDOW } from '#src/ui/windows.ts';

export const Cap = ({ text, className = '' }: { text: string; className?: string }) => (
  <kbd className={`rounded-sm bg-hover px-1 font-sans text-xs font-medium text-fg ${className}`}>{text}</kbd>
);

/** A button's Cmd key while Cmd alone is held in its window, over the button's bottom-right corner: put it inside the button. */
export function KeyCap({ id }: { id: ShortcutId }) {
  const held = useKeyHints();
  const away = useHintsHome();
  const here = useContext(PaneFocused);
  const first = keysOf(id)[0];
  if (held !== 'mod' || !here || away || !first) return null;
  return <Cap text={keyLabel(first)} className="absolute -right-1.5 -bottom-3 z-10" />;
}

/** The key that goes to a window while Cmd is held, with Option or without, on every window but the one with the keys. */
export function WindowNumber({ className = '' }: { className?: string }) {
  const shown = useKeyHints() !== null;
  const at = useRef<HTMLSpanElement>(null);
  const [n, setN] = useState(-1);
  useLayoutEffect(() => {
    const home = at.current?.closest<HTMLElement>(`[${WINDOW}]`);
    setN(shown && home && home !== keyWindow() ? numberOf(home) : -1);
  }, [shown]);
  const first = n >= 0 && n <= 9 ? keysOf(`window.${n as 0}`)[0] : undefined;
  return (
    <span ref={at} className={first ? `flex items-center gap-1.5 text-xs whitespace-nowrap text-muted ${className}` : 'hidden'}>
      {first && (
        <>
          Go to
          <Cap text={keyLabel(first)} />
        </>
      )}
    </span>
  );
}
