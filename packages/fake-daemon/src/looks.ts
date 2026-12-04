// Each agent's look, a row of the people sheet, kept as its look setting ("" none yet), as the live daemon's AssignLooks gives it.
import { LOOKS } from '@handline/contract';
import type { Session } from '#src/session.ts';

export const lookOf = (s: Session): number | null => (s.settings.look ? Number(s.settings.look) : null);

/** Gives every agent with no look one, once: a seat its agent's, following it; any other the first row no agent holds (row i of
 * the list when all are held). */
export function assignLooks(sessions: Map<string, Session>): void {
  const all = [...sessions.values()];
  const agentOf = (s: Session) => sessions.get(s.fx.view?.hired_from ?? '');
  const held = new Set(all.filter((s) => !agentOf(s)).map(lookOf));
  all.forEach((s, i) => {
    if (agentOf(s) || lookOf(s) !== null) return;
    const l = Array.from({ length: LOOKS.count }, (_, n) => n).find((n) => !held.has(n)) ?? i % LOOKS.count;
    held.add(l);
    s.settings.look = String(l);
  });
  for (const s of all) {
    const of = agentOf(s);
    if (of) s.settings.look = of.settings.look;
  }
}
