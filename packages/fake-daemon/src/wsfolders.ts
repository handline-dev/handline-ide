// workspace.create's folders and setups params, and a worktree setup's checks, as the daemon's createFolders and worktreesetup.Check.
import { posix } from 'node:path';
import type { Workspace } from '@handline/contract';
import { Failure, invalidParams } from '#src/errors.ts';
import { SELF_NODE } from '#src/usage.ts';

/** A folder's worktree setup as repo.set keeps it. */
export type SetupIn = { script: string; copy: string[] };

const SCRIPT_MAX = 4000;

export const HOME = '/Users/me';

/** The home folder or one above it: never made a git checkout. */
export const holdsHome = (f: string) => f === '/' || f === HOME || HOME.startsWith(`${f}/`);

/** The top a folder given to workspace.create is kept as: the git checkout of tops it is or is in, else the folder itself when plain says
 * so or it holds home; any other is not_found. */
export function folderTop(given: string, tops: string[], plain: (folder: string) => boolean): string {
  const folder = given.replace(/^~(?=\/|$)/, HOME).replace(/(.)\/+$/, '$1');
  const at = tops.find((t) => folder === t || folder.startsWith(`${t}/`)) ?? (plain(folder) || holdsHome(folder) ? folder : undefined);
  if (!at) throw new Failure('not_found', `${folder} is not a folder`, { what: 'folder' });
  return at;
}

/** As the daemon's team.SameFolder: a is b, is in it or holds it. */
export const nested = (a: string, b: string) => a === b || a.startsWith(`${b}/`) || b.startsWith(`${a}/`);

/** The git folders of this machine's workspaces that are there (in there), as the daemon's Repos keeps only a folder git finds: a
 * seeded workspace's made-up folder is not. */
export function gitFoldersOf(
  list: Workspace[],
  known: { repos: { path: string }[]; recent: { path: string }[] },
  more: string[],
): string[] {
  const there = [...known.repos, ...known.recent].map((r) => r.path).concat(more);
  return list
    .filter((w) => w.machine === SELF_NODE)
    .flatMap((w) => w.folders.filter((f) => f.git && there.includes(f.path)).map((f) => f.path));
}

/** The first copy path that is not a path inside the repo, else undefined. */
export function badCopy(copy: string[]): string | undefined {
  return copy.find((c, i) => {
    const clean = posix.normalize(c);
    const outside = clean === '.' || clean === '..' || clean.startsWith('../');
    const twice = copy.indexOf(c) < i;
    const inGit = clean.split('/')[0] === '.git';
    const absolute = !c || c.startsWith('/');
    return absolute || outside || inGit || twice;
  });
}

/** Why a script is refused, else undefined. */
export const badScript = (script: string): string | undefined =>
  script.length > SCRIPT_MAX ? `script is text of at most ${SCRIPT_MAX} characters` : undefined;

/** workspace.create's folders (the other folders, in order, each kept as topOf says) and setups (by kept path, a key being folder, whose
 * top is top, or one of folders, as given or as kept). Folders that overlap, or a setups key or value that is wrong, are bad_request. */
export function createFolders(
  p: Record<string, unknown>,
  { topOf, folder, top }: { topOf: (folder: string) => string; folder: string | undefined; top: string | undefined },
): { extra: string[]; setups: Map<string, SetupIn> } {
  const given = new Map<string, string>(folder && top ? [[folder, top]] : []);
  const extra: string[] = [];
  if (p.folders !== undefined && p.folders !== null) {
    const list = p.folders;
    if (!Array.isArray(list) || list.some((f) => typeof f !== 'string' || !f.trim()))
      throw invalidParams('folders is a list of folders', 'folders');
    for (const f of list as string[]) {
      const kept = topOf(f);
      const at = [top, ...extra].find((x) => x && nested(x, kept));
      if (at) throw invalidParams(`folders: ${at} and ${kept} are one folder or one holds the other`, 'folders');
      given.set(f, kept);
      extra.push(kept);
    }
  }
  return { extra, setups: createSetups(p.setups, given) };
}

function createSetups(v: unknown, given: Map<string, string>): Map<string, SetupIn> {
  const out = new Map<string, SetupIn>();
  if (v === undefined || v === null) return out;
  if (typeof v !== 'object' || Array.isArray(v)) throw invalidParams('setups is an object of setups keyed by folder', 'setups');
  for (const [path, raw] of Object.entries(v)) {
    const top = given.get(path) ?? ([...given.values()].includes(path) ? path : undefined);
    if (!top) throw invalidParams(`setups names "${path}", which is not folder or one of folders`, 'setups');
    if (typeof raw !== 'object' || raw === null || Array.isArray(raw))
      throw invalidParams('a setup is an object with script and copy', 'setups');
    const { script, copy } = raw as { script?: unknown; copy?: unknown };
    if (script != null && typeof script !== 'string') throw invalidParams("a setup's script is text", 'setups');
    if (copy != null && !(Array.isArray(copy) && copy.every((c): c is string => typeof c === 'string')))
      throw invalidParams("a setup's copy is a list of paths", 'setups');
    const s = { script: (script ?? '').trim(), copy: (copy ?? []).map((c) => c.trim()) };
    if (out.has(top)) throw invalidParams(`setups names ${top} twice`, 'setups');
    const bad =
      badScript(s.script) ?? (badCopy(s.copy) !== undefined ? `copy path "${badCopy(s.copy)}" is not a path inside the repo` : '');
    if (bad) throw invalidParams(`the setup of ${top}: ${bad}`, 'setups');
    out.set(top, s);
  }
  return out;
}
