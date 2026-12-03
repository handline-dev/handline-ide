// Where the app runs from: an app opened from Downloads or a disk image runs from a read-only copy macOS made (App Translocation), where an
// update cannot write. Electron's own move puts it in /Applications and starts it there.
import fs from 'node:fs';
import path from 'node:path';
import { app } from 'electron';
import { moveAtStart } from '#src/pkg-update.ts';

const mark = (name: string) => path.join(app.getPath('userData'), name);
/** Set before a move an update asked for: the moved app updates at once. */
const UPDATE_AFTER_MOVE = 'update-after-move';

export const isMisplaced = () =>
  moveAtStart({ packaged: app.isPackaged, inApplications: app.isInApplicationsFolder(), appPath: app.getAppPath() });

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

/** At start, an app outside /Applications moves there with no question; a move that fails is tried again at the next start. */
export function moveIfMisplaced(): void {
  if (isMisplaced()) moveToApplications(false);
}
