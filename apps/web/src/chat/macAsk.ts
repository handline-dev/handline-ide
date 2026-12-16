// The words of a command's macOS permission windows that are still up.
import type { MacAsk } from '@handline/client';
import { useMachines } from '#src/connection/PlaceWord.tsx';

const FOLDER = / folder$/;

/** The windows still up: their names, short of "folder" when all of several are folders. */
function upOf(m: MacAsk) {
  const names = m.asks.filter((a) => a.state === 'waiting').map((a) => a.name);
  const folders = names.length > 1 && names.every((n) => FOLDER.test(n));
  return { names: folders ? names.map((n) => n.replace(FOLDER, '')) : names, folders };
}

/** A row's title, the one window's name or how many ("2 folders"), and the names when there are several. */
export function macAskTitle(m: MacAsk): { title: string; names: string } {
  const { names, folders } = upOf(m);
  if (names.length < 2) return { title: names[0] ?? '', names: '' };
  return { title: `${names.length} ${folders ? 'folders' : 'windows'}`, names: names.join(', ') };
}

/** All of them in one phrase: "Desktop, Documents folders". */
export function macAskNames(m: MacAsk): string {
  const { names, folders } = upOf(m);
  return names.join(', ') + (folders ? ' folders' : '');
}

/** Where the person answers: the macOS window here, or the other Mac by name. */
export function useAnswerWhere(m: MacAsk): string {
  return useMachines().self(m.node) ? 'Answer in the macOS window' : `Answer on ${m.machine}`;
}
