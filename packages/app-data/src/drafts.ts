import { useSyncExternalStore } from 'react';
import { port } from '#src/port.ts';

/** Drafts by agent, kept on the device: a half-written message waits through a tab switch or a reload. */
let held: Record<string, string> | undefined;
const all = () => (held ??= port().kept.read<Record<string, string>>('drafts', {}));
const keep = (agent: string, text: string) => {
  const drafts = all();
  if (text) drafts[agent] = text;
  else delete drafts[agent];
  port().kept.write('drafts', drafts);
  showing.forEach((f) => f());
};

const showing = new Set<() => void>();
const onDraft = (f: () => void) => {
  showing.add(f);
  return () => void showing.delete(f);
};

/** An agent's draft; it outlives the composer that shows it, and what writes it later shows in the next one. */
export function useDraft(agent: string) {
  const draft = useSyncExternalStore(onDraft, () => all()[agent] ?? '');
  const setDraft = (next: string | ((d: string) => string)) => keep(agent, typeof next === 'function' ? next(all()[agent] ?? '') : next);
  return [draft, setDraft] as const;
}
