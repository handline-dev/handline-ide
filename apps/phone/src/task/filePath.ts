/** A path as a text writes it, without the line it points at: `src/a.ts:12` is `src/a.ts`. */
export const pathOf = (written: string): string => written.replace(/:\d+(?:[:-]\d+)?$/, '').replace(/^\.\//, '');

/** The changed file a written path means: the same path, or the only one ending in it (a text often leaves the front out). */
export function changedFile<F extends { path: string }>(files: readonly F[], written: string): F | undefined {
  const path = pathOf(written);
  const same = files.find((f) => f.path === path);
  if (same) return same;
  // An absolute path ends in the repo's own.
  const near = files.filter((f) => f.path.endsWith(`/${path}`) || path.endsWith(`/${f.path}`));
  return near.length === 1 ? near[0] : undefined;
}
