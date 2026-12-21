import { port } from '#src/port.ts';
import { newOperationId } from '#src/send-ops.ts';

/** One file or a folder with every file at its path inside the folder. */
export type Dropped = { kind: 'file' | 'folder'; name: string; files: { path: string; file: File }[] };
export type DraftKey = { daemon: string; person: string; key: string };
export type KeptFile = Dropped & { entry: string };

type Entry = {
  id: string;
  kind: Dropped['kind'];
  name: string;
  files: { path: string; name: string; type: string }[];
};

const listOf = (box: string) => `chat-files/${box}`;
const read = (box: string) => port().kept.read<Entry[]>(listOf(box), []);
const blobKey = (box: string, id: string, index: number) => `chat:${box}:${id}:${index}`;
const keyOf = (box: string, id: string) => `chat-file-draft/${JSON.stringify([box, id])}`;

export const keptDraft = (box: string, id: string) => port().kept.read<DraftKey | undefined>(keyOf(box, id), undefined);
export const setKeptDraft = (box: string, id: string, draft?: DraftKey) => port().kept.write(keyOf(box, id), draft);

async function change(box: string, update: (list: Entry[]) => Entry[]) {
  const save = () => {
    const next = update(read(box));
    port().kept.write(listOf(box), next.length ? next : undefined);
    if (JSON.stringify(read(box)) !== JSON.stringify(next)) throw new Error('Could not save the attachment list');
  };
  const locks = globalThis.navigator?.locks;
  if (locks) await locks.request(listOf(box), save);
  else save();
}

const owned = new Map<string, () => void>();

async function claim(box: string, id: string): Promise<boolean> {
  const name = keyOf(box, id);
  if (owned.has(name)) return false;
  const locks = globalThis.navigator?.locks;
  if (!locks) {
    owned.set(name, () => {});
    return true;
  }
  return new Promise<boolean>((resolve, reject) => {
    void locks
      .request(name, { ifAvailable: true }, (lock) => {
        if (!lock) return resolve(false);
        return new Promise<void>((release) => {
          owned.set(name, release);
          resolve(true);
        });
      })
      .catch(reject);
  });
}

/** The entry is visible to other windows only once it is owned, with its files available. */
export async function keepAdded(box: string, dropped: Dropped): Promise<string> {
  const id = newOperationId();
  await claim(box, id);
  const keys = dropped.files.map((_, index) => blobKey(box, id, index));
  try {
    const written = await Promise.allSettled(dropped.files.map(({ file }, index) => port().files.put(keys[index], file)));
    if (written.some((write) => write.status === 'rejected')) throw new Error('Could not save the attachment files');
    await change(box, (list) => [
      ...list,
      {
        id,
        kind: dropped.kind,
        name: dropped.name,
        files: dropped.files.map(({ path, file }) => ({ path, name: file.name, type: file.type })),
      },
    ]);
    return id;
  } catch (error) {
    await Promise.allSettled(keys.map((key) => port().files.drop(key)));
    release(box, id);
    throw error;
  }
}

function release(box: string, id: string) {
  const name = keyOf(box, id);
  owned.get(name)?.();
  owned.delete(name);
}

/** Drops only the entry owned by this window. The caller has already disposed of or transferred its upload key. */
export async function dropKept(box: string, id: string) {
  const entry = read(box).find((candidate) => candidate.id === id);
  await change(box, (list) => list.filter((candidate) => candidate.id !== id));
  setKeptDraft(box, id);
  release(box, id);
  await Promise.all(entry?.files.map((_, index) => port().files.drop(blobKey(box, id, index))) ?? []);
}

/** Restores only entries no live window owns. Missing files are returned so their abandoned upload can still be given back. */
export async function takeKept(box: string, daemon?: string): Promise<KeptFile[]> {
  const restored: KeptFile[] = [];
  for (const entry of read(box)) {
    const draft = keptDraft(box, entry.id);
    if (daemon && draft && draft.daemon !== daemon) continue;
    if (!(await claim(box, entry.id))) continue;
    if (!read(box).some(({ id }) => id === entry.id)) {
      release(box, entry.id);
      continue;
    }
    const blobs = await Promise.all(entry.files.map((_, index) => port().files.get(blobKey(box, entry.id, index))));
    restored.push({
      entry: entry.id,
      kind: entry.kind,
      name: entry.name,
      files: blobs.every(Boolean)
        ? entry.files.map((file, index) => ({ path: file.path, file: new File([blobs[index]!], file.name, { type: file.type }) }))
        : [],
    });
  }
  return restored;
}
