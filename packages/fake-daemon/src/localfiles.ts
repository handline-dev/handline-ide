// Files on the fake's machine that a call names by absolute path (task.comment.add files): fixtures a test or demo sets,
// never the real disk. A folder is any path a fixture lies under.
import { invalidParams } from '#src/errors.ts';

export type LocalFiles = Map<string, { mime: string; data: Buffer }>;

/** Only what the daemon keeps on one line: printable characters and the plain space, so no no-break space or joiner. */
const oneLine = (s: string) => /^[\p{L}\p{M}\p{N}\p{P}\p{S} ]*$/u.test(s);

/** Whether rel is a path inside a folder: parts between `/`, none empty, `.` or `..`, and no leading `/`. */
export const validRel = (rel: string): boolean =>
  Buffer.byteLength(rel) <= 1024 &&
  !rel.includes('\\') &&
  oneLine(rel) &&
  rel.split('/').every((part) => part !== '' && part !== '.' && part !== '..' && Buffer.byteLength(part) <= 255);

/** The files param: at most `max` paths, checked before any is looked up. */
export function filePaths(files: unknown, max: number): string[] {
  if (files === undefined || files === null) return [];
  if (!Array.isArray(files) || files.length > max || !files.every((x) => typeof x === 'string'))
    throw invalidParams(`files is a list of at most ${max} absolute file paths`, 'files');
  return files;
}
