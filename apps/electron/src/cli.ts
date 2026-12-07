// The `hl` command an installed app carries: whether it is on the person's PATH, and the link that puts it there.
import fs from 'node:fs';
import path from 'node:path';
import { sameBuild } from '@handline/app-core/shared';
import type { Bundle } from '#src/bundle.ts';

export interface CliState {
  /** The app carries an `hl` (it is an installed app). */
  bundled: boolean;
  /** `dir/hl` is a link to the bundled one. */
  linked: boolean;
  /** Where the link goes. */
  link: string;
}

export function cliState(bundled: string | null, dir: string): CliState {
  const link = path.join(dir, 'hl');
  let target = '';
  try {
    target = fs.readlinkSync(link);
  } catch {
    /* no link, or a real file */
  }
  return { bundled: !!bundled, linked: !!bundled && target === bundled, link };
}

/** Links `dir/hl` to the bundled `hl`. Another file there is never replaced: it throws with a sentence saying so. */
export function linkCli(bundled: string, dir: string): void {
  const link = path.join(dir, 'hl');
  fs.mkdirSync(dir, { recursive: true });
  try {
    if (fs.lstatSync(link).isSymbolicLink()) fs.unlinkSync(link);
    else throw new Error(`${link} is already a file: remove it first`);
  } catch (e) {
    if ((e as NodeJS.ErrnoException).code !== 'ENOENT') throw e;
  }
  fs.symlinkSync(bundled, link);
}

export interface KeepCli {
  /** What the installed app carries; null for a run from a checkout. */
  bundle: Bundle | null;
  /** The handlined this run starts (HANDLINE_HANDLINED). */
  handlined: string | undefined;
  /** The home is the person's own ~/.handline, not a scratch one. */
  ownHome: boolean;
  /** The build of the daemon this app keeps running; null when it keeps none (it only attaches, or none answers). */
  daemon: string | null;
  /** The app's own build. */
  app: string | null;
  dir: string;
}

/** While the live daemon is the bundle's, `dir/hl` follows the bundled hl, so hl and the daemon are one build; a dev setup with a
 * daemon of its own is left alone. Returns the line to log when it relinked or could not, else null. */
export function keepCliLinked(o: KeepCli): string | null {
  const { bundle, daemon, app } = o;
  if (!bundle || o.handlined !== bundle.handlined || !o.ownHome) return null;
  if (!daemon || daemon === 'unknown' || !app || !sameBuild(daemon, app)) return null;
  const { linked, link } = cliState(bundle.hl, o.dir);
  if (linked) return null;
  try {
    linkCli(bundle.hl, o.dir);
  } catch (e) {
    return `hl was not relinked: ${(e as Error).message}`;
  }
  return `relinked ${link} to ${bundle.hl}`;
}
