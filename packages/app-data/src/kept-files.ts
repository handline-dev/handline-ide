// The files of an agent's unsent message, kept on the device so they are still there after a reload: each added file or folder is an
// entry, its blobs among the port's files and the list among its small values. Restored entries go up again; the daemon drops an unsent upload
// of its own after a day.
import { port } from '#src/port.ts';
import { newOperationId } from '#src/send-ops.ts';

/** One thing added to a message: a file, or a folder with every file under it at its path inside the folder. */
export type Dropped = { kind: 'file' | 'folder'; name: string; files: { path: string; file: File }[] };

type Entry = { id: string; kind: Dropped['kind']; name: string; files: { path: string; name: string; type: string }[] };

const read = (agent: string) => port().kept.read<Entry[]>(listOf(agent), []);
const write = (agent: string, list: Entry[] | undefined) => port().kept.write(listOf(agent), list);
const listOf = (agent: string) => `chat-files/${agent}`;
const prefix = (agent: string, id = '') => `chat:${agent}:${id}`;
const blobKey = (agent: string, id: string, i: number) => `${prefix(agent, id)}:${i}`;

/** Keeps a dropped file or folder; answers its entry id. */
export function keepAdded(agent: string, d: Dropped): string {
  const id = newOperationId();
  d.files.forEach((f, i) => void port().files.put(blobKey(agent, id, i), f.file));
  const entry: Entry = {
    id,
    kind: d.kind,
    name: d.name,
    files: d.files.map((f) => ({ path: f.path, name: f.file.name, type: f.file.type })),
  };
  write(agent, [...read(agent), entry]);
  return id;
}

export function dropKept(agent: string, id: string) {
  const list = read(agent);
  const e = list.find((x) => x.id === id);
  if (!e) return;
  e.files.forEach((_, i) => void port().files.drop(blobKey(agent, id, i)));
  write(
    agent,
    list.filter((x) => x.id !== id),
  );
}

export async function dropAllKept(agent: string) {
  write(agent, undefined);
  for (const k of await port().files.keys(prefix(agent))) void port().files.drop(k);
}

/** What was kept for `agent`, read back as dropped entries and taken off the list (adding them keeps them again). An entry whose
 * blobs are gone is left out. Only the entries read are taken: one kept while their blobs are read stays, with its blobs. */
export async function takeKept(agent: string): Promise<Dropped[]> {
  const list = read(agent);
  if (!list.length) return [];
  const out: Dropped[] = [];
  for (const e of list) {
    const blobs = await Promise.all(e.files.map((_, i) => port().files.get(blobKey(agent, e.id, i))));
    if (blobs.every(Boolean))
      out.push({
        kind: e.kind,
        name: e.name,
        files: e.files.map((f, i) => ({ path: f.path, file: new File([blobs[i]!], f.name, { type: f.type }) })),
      });
  }
  const taken = new Set(list.map((e) => e.id));
  const left = read(agent).filter((e) => !taken.has(e.id));
  write(agent, left.length ? left : undefined);
  const keys = await port().files.keys(prefix(agent));
  const kept = new Set(read(agent).map((e) => e.id));
  for (const k of keys) if (!kept.has(k.slice(prefix(agent).length).split(':')[0])) void port().files.drop(k);
  return out;
}
