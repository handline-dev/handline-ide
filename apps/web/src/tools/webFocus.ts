// Which web tab has the keys, which the shell's menu is told: its Find, Open Location and Reload act on that tab only.
import { shell } from '#src/shell.ts';
import { covered } from '#src/ui/layers.tsx';
import { keyWindow } from '#src/ui/windows.ts';

/** The web tab whose page is in the window with the keys (its canvas, WebCanvas.tsx), null for none. */
const focusedTab = (): string | null =>
  covered() ? null : (keyWindow()?.querySelector<HTMLCanvasElement>('canvas[data-web-paint]')?.dataset.webPaint ?? null);

let told: string | null | undefined;
/** Tells the shell when it changes. */
export function tellFocused() {
  const tab = focusedTab();
  if (tab === told) return;
  told = tab;
  void shell()
    ?.webTabFocus?.(tab)
    .catch(() => undefined); // the menu alone hangs on it: no toast
}
