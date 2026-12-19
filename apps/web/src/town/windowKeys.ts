// The keys over the town while no window is up to hold them (Windows.tsx): Cmd+Shift+T opens the last close again. A window that holds
// the keys handles them itself, in its tab bars (Workspace.tsx).
import { useShortcut } from '#src/ui/shortcut.ts';

/** `on`: no tab bar holds the keys; `reopen`: opens the last close again. */
export function useLooseKeys({ reopen, on }: { reopen: () => void; on: boolean }) {
  useShortcut('app.reopen', reopen, { on });
}
