// The file index beside a diff view: its files in runs by folder, a filter on them, and which file is at a scroll position.

export type IndexFile = { path: string; name: string; at: number };
export type IndexGroup = { dir: string; files: IndexFile[] };

/** The files in their order, a folder heading each run of files in it; `at` is a file's place in `paths`. A filter keeps the paths
 *  that hold it, any case. */
export function fileGroups(paths: string[], filter = ''): IndexGroup[] {
  const want = filter.trim().toLowerCase();
  const groups: IndexGroup[] = [];
  paths.forEach((path, at) => {
    if (want && !path.toLowerCase().includes(want)) return;
    const cut = path.lastIndexOf('/');
    const dir = cut < 0 ? '' : path.slice(0, cut);
    const last = groups[groups.length - 1];
    const file = { path, name: path.slice(cut + 1), at };
    if (last && last.dir === dir) last.files.push(file);
    else groups.push({ dir, files: [file] });
  });
  return groups;
}

/** The index of the file at `top`: the last whose start is at or above it; 0 above the first. `starts` rise. */
export function fileAt(starts: number[], top: number): number {
  let lo = 0;
  let hi = starts.length - 1;
  let found = 0;
  while (lo <= hi) {
    const mid = (lo + hi) >> 1;
    if (starts[mid]! <= top) {
      found = mid;
      lo = mid + 1;
    } else hi = mid - 1;
  }
  return found;
}

/** A file's height before it is drawn: its header and a line per changed line, so the scrollbar is near true before it loads. */
export const fileEstimate = (lines: number, line = 20, header = 36) => header + Math.max(1, lines) * line + 8;
