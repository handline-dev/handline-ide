// AgentView.waits_on as the daemon reads it from the board.
import type { AgentView } from '@handline/contract';
import type { Row } from '#src/taskstore.ts';
import { FOUNDER } from '#src/founder.ts';

type WaitsOn = NonNullable<AgentView['waits_on']>;
type Waited = NonNullable<WaitsOn['tasks']>[number];

/** Every task an agent's held tasks all wait on, the first with its holder and how many more; null when one held task waits on nothing. */
export function waitsOn({
  rows,
  agent,
  current,
  open,
}: {
  rows: readonly Row[];
  agent: string;
  current: number | null;
  open: (id: number) => boolean;
}): WaitsOn | null {
  const live = rows.filter((t) => open(t.id));
  const acting = (t: Row) => t.acting ?? t.to;
  const held = live.filter((t) => (t.to === agent && (t.id === current || t.state !== 'draft')) || (acting(t) === agent && t.to !== agent));
  const stateOf = (t: Row): Waited['state'] => {
    if (t.state === 'draft') return 'draft';
    if (acting(t) === FOUNDER && t.to !== FOUNDER) return 'waiting';
    if (t.state === 'doing') return t.blockers.some((b) => open(b.task)) ? 'blocked' : 'doing';
    return 'queued';
  };
  const found: Waited[] = [];
  const add = (t: Row, holder: string | null, held: number) => {
    if (!found.some((f) => f.task === t.id))
      found.push({ task: t.id, state: stateOf(t), acting: holder === 'gate' ? null : holder, for: held });
  };
  for (const t of held) {
    if (acting(t) !== agent) {
      add(t, acting(t), t.id);
      continue;
    }
    // a story waits on the work under it only through its recorded waits
    const kids = live.filter((r) => r.parent === t.id && !t.ownPart).sort((a, b) => (a.priority ?? 2) - (b.priority ?? 2) || a.id - b.id);
    const on = [
      ...t.blockers
        .map((b) => b.task)
        .filter(open)
        .sort((a, b) => a - b),
      ...kids.map((r) => r.id),
    ];
    if (!on.length) return null;
    for (const id of on) {
      const b = live.find((r) => r.id === id)!;
      const holder = b.state === 'draft' && acting(b) === b.to ? null : acting(b); // a draft with no turn on it waits on no one
      if (holder !== agent) add(b, holder, t.id);
    }
  }
  if (!found.length) return null;
  const founder = found.some((f) => f.state === 'waiting' || f.acting === FOUNDER);
  return { task: found[0].task, holder: found[0].acting, more: found.length - 1, tasks: found, founder };
}
