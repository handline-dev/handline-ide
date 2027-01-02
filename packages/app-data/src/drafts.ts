import { useSyncExternalStore } from 'react';
import { port } from '#src/port.ts';
import { useData } from '#src/data-context.ts';

const STORAGE = 'cluster-drafts';
const draftKey = (daemon: string, box: string) => JSON.stringify([daemon, box]);

let held: Record<string, string> | undefined;
const all = () => (held ??= port().kept.read<Record<string, string>>(STORAGE, {}));
const keep = (key: string, text: string) => {
  const drafts = all();
  if (text) drafts[key] = text;
  else delete drafts[key];
  port().kept.write(STORAGE, drafts);
  showing.forEach((f) => f());
};

const showing = new Set<() => void>();
const onDraft = (f: () => void) => {
  showing.add(f);
  return () => void showing.delete(f);
};

/** A composer's draft in this cluster, kept through tab switches and reloads. */
export function useDraft(box: string) {
  const { daemon } = useData();
  const key = draftKey(daemon, box);
  const read = () => all()[key] ?? '';
  const draft = useSyncExternalStore(onDraft, read);
  const setDraft = (next: string | ((draft: string) => string)) => keep(key, typeof next === 'function' ? next(read()) : next);
  return [draft, setDraft] as const;
}

/** Puts text in a composer's draft from outside it (a link that opens a chat with its message ready), after what is typed there. */
export function useFillDraft() {
  const { daemon } = useData();
  return (box: string, text: string) => {
    const key = draftKey(daemon, box);
    const typed = all()[key] ?? '';
    // What the person already wrote stays: the text goes after it, once.
    if (!typed.includes(text)) keep(key, typed ? `${typed}\n\n${text}` : text);
  };
}
