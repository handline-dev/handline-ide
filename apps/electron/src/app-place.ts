// Where the app runs from: an app opened from Downloads or a disk image runs from a read-only copy macOS made (App Translocation), where an
// update cannot write. Electron's own move puts it in /Applications and starts it there.
import fs from 'node:fs';
import path from 'node:path';
import { app } from 'electron';
import { installedThere, moveAtStart } from '#src/pkg-update.ts';
import { askToMove } from '#src/ask.ts';
import { electronAsk } from '#src/own.ts';
import type { Settings } from '#src/mode.ts';

const mark = (name: string) => path.join(app.getPath('userData'), name);
/** Set before a move an update asked for: the moved app updates at once. */
const UPDATE_AFTER_MOVE = 'update-after-move';

export const isMisplaced = () =>
  moveAtStart({ packaged: app.isPackaged, inApplications: app.isInApplicationsFolder(), appPath: app.getAppPath() });

/** Moves the app to /Applications and starts it there; false when it could not, or when an app is already installed there (this one keeps running where it is). */
export function moveToApplications(forUpdate: boolean): boolean {
  let moved = false;
  if (installedThere(app.getPath('exe'), fs.existsSync)) return false; // never ask Electron to move over it: see installedThere
  try {
    if (forUpdate) fs.writeFileSync(mark(UPDATE_AFTER_MOVE), '');
    // Never replace what is installed: /Applications is shared by every macOS user, and by default Electron trashes an installed app that is not
    // running for this user, then copies itself in; one that fails after the trash leaves no app at all (the other user's running app included).
    // The installedThere check above is the real guard: once the administrator's password is needed, Electron removes the installed app without asking the handler.
    moved = app.moveToApplicationsFolder({ conflictHandler: () => false });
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

/** The start-up question, with Electron's own box and the kept answer. */
export async function askMoveAtStart(settings: { read(): Settings; write(s: Settings): void }): Promise<void> {
  const r = await askToMove({
    misplaced: isMisplaced(),
    skip: settings.read().keepWhereItIs === true,
    ask: electronAsk,
    move: () => moveToApplications(false),
  });
  if (r.dontAsk) settings.write({ ...settings.read(), keepWhereItIs: true });
}
