// Taking tasks over from an offline machine, the same on the Mac and the phone: the machines to pick from.
import type { Node } from '@handline/client';
import { choicesOf, type RunOnChoice } from '#src/task-place.ts';

/** The machines every task of `asks` on `from` can go to, in one list: any shared machine, each shared one, then the reader's own. */
export function takeOverChoices(o: {
  from: string;
  asks: Parameters<typeof choicesOf>[0]['asks'];
  nodes: readonly Node[];
  me: string;
}): RunOnChoice[] {
  // Back online while the pick is open, it is still no place to take them over to.
  const { shared, own } = choicesOf({ ...o, at: o.from, nodes: o.nodes.filter((n) => n.id !== o.from) });
  return [...shared, ...own];
}
