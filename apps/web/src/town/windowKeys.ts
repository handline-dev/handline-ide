// The keys over the town while no window is up to hold them (Windows.tsx): Cmd+Shift+T opens the last close again. A window that holds
// the keys handles them itself, in its tab bars (Workspace.tsx).
import { useEffect } from 'react';
import { isReopenChord } from '#src/layout/tabKeys.ts';

const behindModal = () => !!document.querySelector('[role="dialog"], [role="alertdialog"]');

/** `on`: no tab bar holds the keys; `reopen`: opens the last close again. */
export function useLooseKeys({ reopen, on }: { reopen: () => void; on: boolean }) {
  useEffect(() => {
    if (!on) return;
    const key = (e: KeyboardEvent) => {
      if (behindModal() || !isReopenChord(e)) return;
      e.preventDefault();
      reopen();
    };
    addEventListener('keydown', key);
    return () => removeEventListener('keydown', key);
  });
}
