/** Where a hold's words go in the box, called with the words so far, the box's text and its caret as they are now: the text with the
 *  words in, and the caret after it. Words not placed yet go to the caret; placed ones are replaced where they stand, whatever the
 *  person typed around them. Words the person changed themselves are left alone. */
export function landing() {
  let last = '';
  let placed = '';
  let at = 0;
  return (words: string, now: string, caret: number): { text: string; caret: number } => {
    const from = placed ? stands({ last, placed, at }, now) : caret;
    if (from < 0) return { text: now, caret };
    const to = from + placed.length;
    const before = now.slice(0, from);
    placed = words && before && !/\s$/.test(before) && !/^\s/.test(words) ? ` ${words}` : words;
    at = from;
    last = before + placed + now.slice(to);
    if (caret >= to) return { text: last, caret: caret - to + from + placed.length };
    return { text: last, caret: Math.min(caret, from + placed.length) };
  };
}

/** Where `placed`, at `at` in `last`, is in `now`; -1 when it is no longer there. */
function stands({ last, placed, at }: { last: string; placed: string; at: number }, now: string): number {
  if (now.startsWith(last.slice(0, at + placed.length))) return at;
  const near = Math.max(0, at + now.length - last.length); // text went in or out before it
  const after = now.indexOf(placed, near);
  const back = now.lastIndexOf(placed, near);
  if (after < 0 || back < 0) return Math.max(after, back);
  return after - near < near - back ? after : back;
}
