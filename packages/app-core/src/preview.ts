// Stored text as a one-line preview: the one way a snippet, quote or card line shows text the daemon or a person stored.
import { plainLine } from '#src/chat.ts';
import { renderRefs, type Directory } from '#src/names.ts';

const IMAGE = /!\[([^\]\n]*)\]\([^)\s]+\)/g;

/** One line of stored text as the screens preview it: marks blocks and Markdown dropped, an image link as its caption (or "Image"),
 * each `<@key>` and bare agent or person key as its name, whitespace folded to single spaces.
 * `asked`: the text is a turn's ask shown to the one it asks: its first line with words, a leading mention of the viewer left out. */
export function previewText(d: Directory, text: string | null | undefined, { asked = false } = {}): string {
  if (!text) return '';
  const words = (asked ? askLine(d, text) : text).replace(IMAGE, (_, cap: string) => cap.trim() || 'Image');
  return renderRefs(d, plainLine(words));
}

function askLine(d: Directory, ask: string): string {
  const first = ask.split('\n').find((l) => l.trim()) ?? '';
  const lead = /^\s*<@(?<key>[a-z][a-z0-9.-]*)>[\s,:]*/.exec(first);
  const key = lead?.groups?.key;
  const mine = key === 'human' || (!!d.me && key === d.me);
  return lead && mine ? first.slice(lead[0].length) : first;
}
