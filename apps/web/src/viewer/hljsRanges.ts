// highlight.js's HTML read back as ranges of the plain text, so an editor can mark them with the same classes the diffs use. Pure.

/** One `<span class>` of the highlighter's output: where it starts and ends in the text, and its class. */
export type ClassRange = { from: number; to: number; cls: string };

const ENTITY: Record<string, string> = { amp: '&', lt: '<', gt: '>', quot: '"', '#x27': "'", '#39': "'" };
const TOKEN = /<span class="(?<cls>[^"]*)">|<\/span>|&(?<entity>amp|lt|gt|quot|#x27|#39);|[^<&]+|[<&]/g;

/** The ranges of every span in `html`, outer before inner where they start together. The highlighter writes only spans and the
 * entities above; anything else is counted as the text it is. */
export function hljsRanges(html: string): ClassRange[] {
  const out: ClassRange[] = [];
  const open: { from: number; cls: string }[] = [];
  let at = 0;
  for (const m of html.matchAll(TOKEN)) {
    const { cls, entity } = m.groups ?? {};
    if (cls !== undefined) open.push({ from: at, cls });
    else if (m[0] === '</span>') {
      const s = open.pop();
      if (s && at > s.from) out.push({ from: s.from, to: at, cls: s.cls });
    } else at += entity !== undefined ? ENTITY[entity].length : m[0].length;
  }
  return out.sort((a, b) => a.from - b.from || b.to - a.to);
}
