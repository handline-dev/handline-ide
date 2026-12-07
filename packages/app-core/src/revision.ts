// A revised text against what it revises: which of its blocks changed, and whether a passage the founder quoted still stands.

const linesOf = (text: string): string[] =>
  text
    .split('\n')
    .map((l) => l.replace(/^\s*(?:[-*+]|\d+[.)])\s+/, '').trim())
    .filter(Boolean);

/** A test for a block's source (a marked token's raw): true when it has a line, trimmed and not empty, that `earlier` lacks. */
export const changedSince = (earlier: string): ((raw: string) => boolean) => {
  const was = new Set(linesOf(earlier));
  return (raw) => linesOf(raw).some((l) => !was.has(l));
};

/** Markdown as its words: quote, heading and list marks, emphasis and link syntax dropped, whitespace collapsed. */
export const plainText = (md: string): string =>
  md
    .split('\n')
    .map((l) => l.replace(/^\s*(?:>\s?)+/, '').replace(/^\s*(?:#{1,6}\s+|[-*+]\s+|\d+[.)]\s+)/, ''))
    .join(' ')
    .replace(/!?\[([^\]]*)\]\([^)]*\)/g, '$1')
    .replace(/[*_`~]/g, '')
    .replace(/\s+/g, ' ')
    .trim();

/** One text's versions, oldest first. */
export type Versions = readonly { at: string; text: string }[];

export type QuoteState = 'changed' | 'unchanged';

/** A quote (`raw`, its `> ` lines) in a remark written at `at`: its source is the text whose version then held its words. Once that
 * text has a later version, 'changed' when the newest no longer holds them, else 'unchanged'; null before a revision or with no source. */
export function quoteState(raw: string, at: string, sources: readonly Versions[]): QuoteState | null {
  const words = plainText(raw);
  if (!words) return null;
  const when = Date.parse(at);
  for (const versions of sources) {
    const then = versions.filter((v) => Date.parse(v.at) <= when).at(-1);
    if (!then || !plainText(then.text).includes(words)) continue;
    const newest = versions.at(-1)!;
    if (newest === then) continue;
    return plainText(newest.text).includes(words) ? 'unchanged' : 'changed';
  }
  return null;
}

/** A comment and what revises it, as chains of versions: each chain starts at a comment nothing revises before it. */
export function revisionChains(comments: readonly { id: number; at: string; text: string; revises?: number | null }[]): Versions[] {
  const next = new Map(comments.flatMap((c) => (c.revises != null ? [[c.revises, c] as const] : [])));
  const revising = new Set(next.values());
  return comments
    .filter((c) => !revising.has(c))
    .map((c) => {
      const chain = [{ at: c.at, text: c.text }];
      for (let n = next.get(c.id); n; n = next.get(n.id)) chain.push({ at: n.at, text: n.text });
      return chain;
    });
}
