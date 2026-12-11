import { useState } from 'react';
import { read, write } from '#src/persist/kv.ts';

/** Drafts by agent, kept per browser: a half-written message waits through a tab switch or a reload. */
const drafts = read<Record<string, string>>('drafts', {});
const keep = (agent: string, text: string) => {
  if (text) drafts[agent] = text;
  else delete drafts[agent];
  write('drafts', drafts);
};

/** An agent's draft; it outlives the composer that shows it. */
export function useDraft(agent: string) {
  const [draft, set] = useState(() => drafts[agent] ?? '');
  const [shown, setShown] = useState(agent);
  if (shown !== agent) {
    setShown(agent);
    set(drafts[agent] ?? '');
  }
  // Kept outside the state's updater, which need not run once the composer is gone.
  const setDraft = (next: string | ((d: string) => string)) => {
    const v = typeof next === 'function' ? next(drafts[agent] ?? '') : next;
    keep(agent, v);
    set(v);
  };
  return [draft, setDraft] as const;
}
