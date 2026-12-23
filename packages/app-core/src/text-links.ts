// What in a text opens something: a task, a web address, a file's path.

/** The host of an address, '' when it has none or is not one (a data: page, a half-typed address). */
export const hostOf = (url: string | null | undefined): string => {
  try {
    return url ? new URL(url).host : '';
  } catch {
    return '';
  }
};

export type TextLink = { kind: 'task'; id: string } | { kind: 'web'; url: string } | { kind: 'file'; path: string };

// A task (T1234), a web address, or a path with a / and an extension, from its root (/, ~/) and with an @ in a folder name local-ref-ok
// (/home/me/work/@old/notes.md); a :line after it is kept on the link.
const PATH = String.raw`(?:~?\/)?(?:[\w.@-]+\/)+[\w.@-]+\.[A-Za-z]\w{0,7}(?::\d+)?`;
const LINKS = new RegExp(
  String.raw`((?<![\w@/.-])@[\w.-]*\w|\bT\d{2,}\b|https?:\/\/[^\s<>()]+[^\s<>().,;:!?'"]|(?<![\w/.@~-])${PATH})`,
  'g',
);

/** The text in turns: its plain words at the even places, at the odd ones what can open (linkIn) or an @name. */
export const linkParts = (text: string): string[] => text.split(LINKS);

/** What `s`, whole, opens; null for plain words. */
export function linkIn(s: string): TextLink | null {
  if (/^T\d{2,}$/.test(s)) return { kind: 'task', id: s };
  if (/^https?:\/\//i.test(s)) return { kind: 'web', url: s };
  if (new RegExp(`^${PATH}$`).test(s)) return { kind: 'file', path: s };
  return null;
}
