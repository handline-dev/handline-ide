// The files an agent's DevTools command names for a web tab's page (a file input's, a drop's): paths on this Mac, which the page then
// reads. Only files of the agent's own worktree go, as hl browser upload has it (go/cmd/hl/browser_page.go), and none from an agent on
// another machine, whose paths are not this Mac's. The person's own file chooser and drop do not come this way (web-paint/).
import fs from 'node:fs/promises';
import path from 'node:path';

type Params = Record<string, unknown>;

/** The files a command names and what puts others in their place, or null for a command that names none. */
function named(method: string, params: Params): { files: unknown; put: (files: string[]) => Params } | null {
  if (method === 'DOM.setFileInputFiles') return { files: params.files, put: (files) => ({ ...params, files }) };
  const data = method === 'Input.dispatchDragEvent' ? params.data : undefined;
  if (typeof data !== 'object' || data === null || !('files' in data)) return null;
  return { files: data.files, put: (files) => ({ ...params, data: { ...data, files } }) };
}

/** The real path of a file inside `top`. One answer for every other path, so it tells nothing of what else is on this Mac. A folder is
 * none: the page would read what its links point to. */
async function inside(top: string, given: unknown): Promise<string> {
  const real = typeof given === 'string' && path.isAbsolute(given) ? await fs.realpath(given).catch(() => null) : null;
  const file = real?.startsWith(top + path.sep) && (await fs.stat(real).catch(() => null))?.isFile();
  if (!real || !file) throw new Error(`${String(given)} is not a file in your worktree ${top}`);
  return real;
}

/** The command as it goes to the page: each file it names by its real path, inside the folder `root` answers. `root` throws when the
 * agent may give no file, and is not asked for a command that names none, which goes as it came. */
export async function ownFiles(method: string, params: Params, root: () => Promise<string>): Promise<Params> {
  const n = named(method, params);
  if (!n) return params;
  if (!Array.isArray(n.files)) throw new Error('files is a list of whole paths');
  if (!n.files.length) return params;
  const given = await root();
  const top = await fs.realpath(given).catch(() => null);
  if (!top) throw new Error(`your worktree ${given} is not on the machine this page is shown on`); // copy-ok: read by the agent
  const files: string[] = [];
  for (const f of n.files) files.push(await inside(top, f));
  return n.put(files);
}

export interface RootDeps<P> {
  /** The agent driving the page and the node it runs on, as the daemon said; undefined when none drives it. */
  user(page: P): { agent: string; node: string } | undefined;
  /** Whether `node` is another machine than this Mac. */
  away(node: string): boolean;
  /** The agent's worktree as the daemon says it, never as the agent does; null when it has none. */
  worktreeOf(agent: string): Promise<string | null>;
}

/** The folder the agent driving a page may give it files from: its worktree, when it runs on this Mac. Throws why there is none. */
export const agentRoot =
  <P>(d: RootDeps<P>) =>
  async (page: P): Promise<string> => {
    const user = d.user(page);
    if (!user) throw new Error('no agent drives this page: it takes no files');
    if (d.away(user.node)) throw new Error('this page is shown on another machine than you run on: your files do not reach it'); // copy-ok: read by the agent
    const worktree = await d.worktreeOf(user.agent).catch(() => null);
    if (!worktree) throw new Error('a page takes files of your worktree, and you have none');
    return worktree;
  };
