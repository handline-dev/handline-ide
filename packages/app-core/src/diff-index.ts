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

/** The file that shows most between `top` and `bottom`: the most of its height in view; the first of a tie; 0 for none. */
export function fileMostShown(spans: { start: number; end: number }[], top: number, bottom: number): number {
  let best = 0;
  let most = 0;
  spans.forEach(({ start, end }, i) => {
    const shown = Math.min(end, bottom) - Math.max(start, top);
    if (shown > most) {
      most = shown;
      best = i;
    }
  });
  return best;
}

/** A file's height before it is drawn: its header and a line per changed line, so the scrollbar is near true before it loads. */
export const fileEstimate = (lines: number, line = 20, header = 36) => header + Math.max(1, lines) * line + 8;
