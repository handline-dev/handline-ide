/* eslint-disable handline/copy -- the owner-approved notes of the Data page, written as sentences */
// Settings > Data: what data.status says as one list of items (the tasks and chats, then each workspace with its folders), each with its
// tone, and the worst of them as the page's one verdict line.
import { useRead } from '@handline/app-data';
import type { Methods } from '@handline/client';

type Status = Methods['data.status']['result'];
export type Copy = Status['chats'][number];

/** red: only one copy; amber: a copy exists but some branches are in one place; green: safe. */
export type Tone = 'red' | 'amber' | 'green';

export type FolderRow = { name: string; copies: number; tone: Tone; note: string; repo: string | null; branchesOnlyHere: number };

export type Item =
  | { kind: 'chats'; key: 'chats'; name: 'Tasks and chats'; copies: number; tone: Tone; note: string; holders: Copy[] }
  | { kind: 'workspace'; key: string; name: string; copies: number; tone: Tone; note: string; node: string; folders: FolderRow[] };

/** A copy that is not stopped keeps up, or is held by the daemon on its own: it counts. */
const counts = (c: Copy) => c.state !== 'stopped';

/** The tasks and chats are on one machine while another of the team's could be shared to keep a copy. */
export const lacksCopy = (status: Status) => status.shareable && !hasCopy(status);

/** Another device keeps the tasks and chats too. */
export const hasCopy = (status: Status) => status.chats.filter(counts).length >= 2;

export const copiesWord = (n: number) => (n === 1 ? '1 copy' : `${n} copies`);
export const branchesWord = (n: number) => (n === 1 ? '1 branch' : `${n} branches`);
const foldersWord = (n: number) => (n === 1 ? '1 folder' : `${n} folders`);

const ORDER: Tone[] = ['red', 'amber', 'green'];
const worse = (a: Tone, b: Tone) => (ORDER.indexOf(a) <= ORDER.indexOf(b) ? a : b);

function folderRow(f: Status['workspaces'][number]['folders'][number], where: string): FolderRow {
  const tone: Tone = f.repo === null ? 'red' : f.branches_only_here > 0 ? 'amber' : 'green';
  const note =
    f.repo === null
      ? `Only on ${where} · No repo`
      : f.branches_only_here > 0
        ? `${branchesWord(f.branches_only_here)} only on ${where}`
        : '';
  return { name: f.folder, copies: f.copies, tone, note, repo: f.repo, branchesOnlyHere: f.branches_only_here };
}

/** The items in the order the page lists them. A workspace shows its worst folder; one with a single folder shows that folder's own note. */
export function dataItems(status: Status, nameOf: (node: string) => string, workspaceName: (key: string) => string): Item[] {
  const copies = status.chats.filter(counts).length;
  const main = status.chats.find((c) => c.main);
  // A copy too old to open the data still counts; with no other, nothing takes over until one is updated.
  const others = status.chats.filter((c) => !c.main && counts(c));
  const stuck = copies >= 2 && others.length > 0 && others.every((c) => c.update_needed);
  const chats: Item = {
    kind: 'chats',
    key: 'chats',
    name: 'Tasks and chats',
    copies,
    tone: copies < 2 ? 'red' : stuck ? 'amber' : 'green',
    note:
      copies < 2 && main
        ? `Only on ${nameOf(main.node)} · nothing takes over if it stops`
        : stuck
          ? `Nothing can take over until ${others.length === 1 ? nameOf(others[0].node) : 'a Mac'} is updated`
          : '',
    holders: status.chats,
  };
  const workspaces = status.workspaces.map((w): Item => {
    const where = nameOf(w.node);
    const folders = w.folders.map((f) => folderRow(f, where));
    const tone = folders.reduce<Tone>((t, f) => worse(t, f.tone), 'green');
    const worst = folders.filter((f) => f.tone === tone);
    const copies = folders.length ? Math.min(...folders.map((f) => f.copies)) : 0;
    const note =
      folders.length === 0
        ? 'No folders'
        : folders.length === 1
          ? folders[0].note
          : tone === 'green'
            ? ''
            : `${foldersWord(worst.length)} with ${copiesWord(worst[0].copies)}`;
    return { kind: 'workspace', key: w.workspace, name: workspaceName(w.workspace), copies, tone, note, node: w.node, folders };
  });
  return [chats, ...workspaces];
}

/** The page's top line: the worst state first. The tasks and chats say their own; the rest is counted in folders. */
export function verdictOf(items: Item[]): { tone: Tone; words: string } {
  const folders = items.flatMap((i) => (i.kind === 'workspace' ? i.folders : []));
  const of = (tone: Tone) => folders.filter((f) => f.tone === tone).length;
  const chats = items.find((i) => i.kind === 'chats')?.tone;
  const red = of('red');
  const amber = of('amber');
  if (chats === 'red') return { tone: 'red', words: 'Tasks and chats have no copy' };
  if (red) return { tone: 'red', words: `${foldersWord(red)} with only 1 copy` };
  if (chats === 'amber') return { tone: 'amber', words: 'No device can take over' };
  if (amber) return { tone: 'amber', words: `${foldersWord(amber)} with unpushed branches` };
  return { tone: 'green', words: 'Safe' };
}

/* eslint-disable handline/copy -- the draft is a chat message to the lead, not screen text */
/** What a workspace's lead is asked, written into the message box for the person to edit or send: its red and amber folders, and what to
 *  do about each. A message to an agent, not screen text. */
export function askDraft(item: Extract<Item, { kind: 'workspace' }>, where: string): string {
  const bad = item.folders.filter((f) => f.tone !== 'green');
  const says = bad.map((f) =>
    f.repo === null
      ? `${f.name} has only 1 copy (on ${where}, no repo)`
      : `${f.name} has ${branchesWord(f.branchesOnlyHere)} only on ${where}`,
  );
  const dos = bad.map((f) => (f.repo === null ? `put ${f.name} on GitHub (ask me public or private)` : `push those branches of ${f.name}`));
  return `Data page: in ${item.name}, ${says.join(' and ')}. Please ${dos.join(' and ')}.`;
}

/* eslint-enable handline/copy */

export function useDataStatus() {
  const q = useRead('data.status', {});
  return { status: q.data, loading: q.isPending, error: q.isError, retry: q.refetch };
}
