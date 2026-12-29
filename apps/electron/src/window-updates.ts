// Update automatically (auto-update.ts) on this app's windows: told as they show, hide and close.
import { app, type BrowserWindow } from 'electron';
import { isMisplaced } from '#src/app-place.ts';
import { AutoUpdate } from '#src/auto-update.ts';
import type { Settings, SettingsFile } from '#src/mode.ts';

/** A minimized window, or one of a hidden app, is still open. */
const open = (w: BrowserWindow) => !w.isDestroyed() && (w.isVisible() || w.isMinimized() || app.isHidden());

export function autoUpdateOf(file: SettingsFile, current: Settings, windows: () => [string, BrowserWindow][]): AutoUpdate {
  const auto = new AutoUpdate(file, current, { windowOpen: () => windows().some(([, w]) => open(w)), misplaced: isMisplaced });
  const changed = () => auto.changed();
  app.on('browser-window-created', (_e, w) => {
    w.on('show', changed);
    w.on('hide', changed);
    w.on('minimize', changed);
    w.on('restore', changed);
    w.on('closed', changed);
  });
  return auto;
}
