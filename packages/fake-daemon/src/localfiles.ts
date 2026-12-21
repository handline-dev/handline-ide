// Files on the fake's machine that a call names by absolute path (chat.send refs, task.comment.add files): fixtures a test or demo sets,
// never the real disk. A folder is any path a fixture lies under.
import { Failure, invalidParams, refused } from '#src/errors.ts';

export type LocalFiles = Map<string, { mime: string; data: Buffer }>;

/** Only what the daemon keeps on one line: printable characters and the plain space, so no no-break space or joiner. */
const oneLine = (s: string) => /^[\p{L}\p{M}\p{N}\p{P}\p{S} ]*$/u.test(s);

/** Whether rel is a path inside a folder: parts between `/`, none empty, `.` or `..`, and no leading `/`. */
export const validRel = (rel: string): boolean =>
  Buffer.byteLength(rel) <= 1024 &&
  !rel.includes('\\') &&
  oneLine(rel) &&
  rel.split('/').every((part) => part !== '' && part !== '.' && part !== '..' && Buffer.byteLength(part) <= 255);

/** chat.send's refs: the owner's, at most `max` with the `named` attachments and none with a task, all checked before any path is looked up. */
export function pathRefs(
  local: LocalFiles,
  p: Record<string, unknown>,
  { owner, named, max }: { owner: boolean; named: number; max: number },
) {
  const list = p.refs;
  if (list === undefined || list === null) return [];
  if (!owner) throw refused({ gate: 'role', reason: "refs name paths on the daemon's machine: the owner's only" });
  const task = p.task !== undefined && p.task !== null;
  if (!Array.isArray(list) || !list.length || list.length + named > max || task)
    throw invalidParams(`refs is 1 to ${max} paths, with the attachments, and not with a task`, 'refs');
  const paths = list.filter((x): x is string => typeof x === 'string' && x !== '' && Buffer.byteLength(x) <= 4096);
  if (paths.length < list.length || new Set(paths).size < list.length) throw invalidParams('refs holds distinct paths', 'refs');
  for (const path of paths) {
    if (!path.startsWith('/') || !oneLine(path) || path.split('/').includes('..'))
      throw invalidParams('refs are absolute paths on one line with no .. part', 'refs');
    const folder = path.replace(/\/*$/, '/');
    if (!local.has(path) && ![...local.keys()].some((x) => x.startsWith(folder)))
      throw new Failure('not_found', `no file or folder at ${path}`, { what: 'path', name: path });
  }
  return paths;
}

/** The files param: at most `max` paths, checked before any is looked up. */
export function filePaths(files: unknown, max: number): string[] {
  if (files === undefined || files === null) return [];
  if (!Array.isArray(files) || files.length > max || !files.every((x) => typeof x === 'string'))
    throw invalidParams(`files is a list of at most ${max} absolute file paths`, 'files');
  return files;
}
