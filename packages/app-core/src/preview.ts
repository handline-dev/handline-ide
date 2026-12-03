// Stored text as a one-line preview: the one way a snippet, quote or card line shows text the daemon or a person stored.
import { plainLine } from '#src/chat.ts';
import { renderRefs, type Directory } from '#src/names.ts';

const IMAGE = /!\[([^\]\n]*)\]\([^)\s]+\)/g;

/** One line of stored text as the screens preview it: marks blocks and Markdown dropped, an image link as its caption (or "Image"),
 * each `<@key>` and bare agent or person key as its name, whitespace folded to single spaces. */
export function previewText(d: Directory, text: string | null | undefined): string {
  if (!text) return '';
  const words = text.replace(IMAGE, (_, cap: string) => cap.trim() || 'Image');
  return renderRefs(d, plainLine(words));
}
