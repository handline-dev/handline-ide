// Where the app runs from: an app opened from Downloads or a disk image runs from a read-only copy macOS made (App Translocation), where an
// update cannot write. Electron's own move puts it in /Applications and starts it there.
import fs from 'node:fs';
import path from 'node:path';
import { app, dialog } from 'electron';
import { misplaced } from '#src/pkg-update.ts';

const mark = (name: string) => path.join(app.getPath('userData'), name);
/** Set before a move an update asked for: the moved app updates at once. */
const UPDATE_AFTER_MOVE = 'update-after-move';
const ASKED = 'asked-move';

export const isMisplaced = () => app.isPackaged && misplaced(app.isInApplicationsFolder(), app.getAppPath());

/** Moves the app to /Applications and starts it there; false when it could not (the app keeps running where it is). */
export function moveToApplications(forUpdate: boolean): boolean {
  let moved = false;
  try {
    if (forUpdate) fs.writeFileSync(mark(UPDATE_AFTER_MOVE), '');
    moved = app.moveToApplicationsFolder();
  } catch {
    /* not moved */
  }
  if (!moved) fs.rmSync(mark(UPDATE_AFTER_MOVE), { force: true }); // a move declined or failed leaves no update to start by itself
  return moved;
}

/** True once, on the first start after a move an update asked for. */
export function takeUpdateAfterMove(): boolean {
  if (!fs.existsSync(mark(UPDATE_AFTER_MOVE))) return false;
  fs.rmSync(mark(UPDATE_AFTER_MOVE), { force: true });
  return true;
}

/** At start, an app outside /Applications asks once to move there. */
export async function offerMove(): Promise<void> {
  if (!isMisplaced() || fs.existsSync(mark(ASKED))) return;
  try {
    fs.writeFileSync(mark(ASKED), '');
  } catch {
    return; // asked again at the next start
  }
  const { response } = await dialog.showMessageBox({
    type: 'question',
    message: 'Move Handline to Applications?',
    buttons: ['Move', 'Not now'],
    defaultId: 0,
    cancelId: 1,
  });
  if (response === 0) moveToApplications(false);
}
