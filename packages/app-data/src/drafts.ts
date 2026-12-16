import { useState } from 'react';
import { port } from '#src/port.ts';

/** Drafts by agent, kept on the device: a half-written message waits through a tab switch or a reload. */
let held: Record<string, string> | undefined;
const all = () => (held ??= port().kept.read<Record<string, string>>('drafts', {}));
const keep = (agent: string, text: string) => {
  const drafts = all();
  if (text) drafts[agent] = text;
  else delete drafts[agent];
  port().kept.write('drafts', drafts);
};

/** An agent's draft; it outlives the composer that shows it. */
export function useDraft(agent: string) {
  const [draft, set] = useState(() => all()[agent] ?? '');
  const [shown, setShown] = useState(agent);
  if (shown !== agent) {
    setShown(agent);
    set(all()[agent] ?? '');
  }
  // Kept outside the state's updater, which need not run once the composer is gone.
  const setDraft = (next: string | ((d: string) => string)) => {
    const v = typeof next === 'function' ? next(all()[agent] ?? '') : next;
    keep(agent, v);
    set(v);
  };
  return [draft, setDraft] as const;
}
