import { goMatches } from '@handline/app-core/shared';

/** The names a search finds, best first: a start match, then a word start, then any other; within each, the view's own workspace's
 *  (`own`) first, then the list's own order. */
export function rankNames(
  names: string[],
  q: string,
  { words, own = () => false }: { words: (name: string) => string; own?: (name: string) => boolean },
): string[] {
  const ownFirst = [...names.filter(own), ...names.filter((n) => !own(n))];
  const items = ownFirst.map((name) => ({ name, label: words(name) }));
  return goMatches(items, q, items.length).map((m) => m.name);
}
