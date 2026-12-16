// What a `file:` link names: its path, the line it points at, and which view shows it. Pure.
import { RpcError } from '@handline/client';

/** A link's path and, when it ends in `:<line>` (or `:<line>:<column>`), that line. */
export type FileLink = { path: string; line?: number };

export function parseFileLink(raw: string): FileLink {
  const g = /^(?<path>.*?):(?<line>\d+)(?::\d+)?$/.exec(raw)?.groups;
  const line = g ? Number(g.line) : 0;
  return g && line > 0 ? { path: g.path, line } : { path: raw };
}

export const isMarkdownPath = (path: string) => /\.(md|markdown)$/i.test(path);

/** A path with a root of its own, which needs no agent's worktree to be in. */
export const isRooted = (path: string) => /^~?\//.test(path);

/** Where a path with no root may be: in `agent`'s worktree, then its workspace's folders; with no agent, in every workspace's, in order. */
export function placesOf(
  path: string,
  {
    agent,
    agents,
    workspaces,
  }: {
    agent: string | null;
    agents: { key: string; workspace?: string | null }[];
    workspaces: { key: string; folders: { path: string }[] }[];
  },
): { agent: string | null; path: string }[] {
  const ws = agents.find((a) => a.key === agent)?.workspace;
  const folders = workspaces.filter((w) => !agent || w.key === ws).flatMap((w) => w.folders);
  return [...(agent ? [{ agent, path }] : []), ...folders.map((f) => ({ agent: null, path: `${f.path}/${path}` }))];
}

/** Whether the daemon turned down the path itself: what is there is not text (file.read), or no file it opens. */
export const badPath = (e: unknown) => e instanceof RpcError && e.code === 'bad_request' && e.data?.field === 'path';

/** Pictures, by their ending. */
export const isPicturePath = (path: string) => /\.(png|jpe?g|gif|webp)$/i.test(path);

/** Files that are never text, so no read is spent on them. */
const BINARY =
  /\.(png|jpe?g|gif|webp|bmp|ico|icns|pdf|zip|gz|tgz|bz2|xz|7z|rar|jar|wasm|exe|dll|so|dylib|o|a|class|pyc|woff2?|ttf|otf|mp3|mp4|mov|webm|wav|sqlite|db)$/i;
export const isBinaryPath = (path: string) => BINARY.test(path);

/** A path split for a header: its folder, with a trailing `/`, and its file name. */
export function splitPath(path: string): { dir: string; name: string } {
  const i = path.lastIndexOf('/');
  return { dir: path.slice(0, i + 1), name: path.slice(i + 1) };
}

/** The tracked files that end with `rel`, so a link written from another folder (a module's own root) still finds its file. */
export function endingWith(paths: string[], rel: string): string[] {
  return paths.filter((p) => p !== rel && p.endsWith(`/${rel}`));
}
