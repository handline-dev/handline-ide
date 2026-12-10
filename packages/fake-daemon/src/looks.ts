// Each agent's look, kept as its look setting (head/top/bottom, "" none yet), as the live daemon's AssignLooks gives it.
import { LOOKS, type AgentLook } from '@handline/contract';
import type { Session } from '#src/session.ts';

const textOf = ({ head, top, bottom }: AgentLook) => `${head}/${top}/${bottom}`;

/** A look from its setting's text; null for none. */
export function lookIn(text: string): AgentLook | null {
  const [head, top, bottom, ...more] = text.split('/');
  const known = (part: keyof AgentLook, v: string) => LOOKS.people.some((p) => p[part] === v);
  return !more.length && known('head', head) && known('top', top) && known('bottom', bottom) ? { head, top, bottom } : null;
}

export const lookOf = (s: Session): AgentLook | null => lookIn(s.settings.look);

/** Gives every agent with no look one, once: a seat its agent's, following it; any other the first person whose head no agent has (person i
 * of the list when all are taken). */
export function assignLooks(sessions: Map<string, Session>): void {
  const all = [...sessions.values()];
  const agentOf = (s: Session) => sessions.get(s.fx.view?.hired_from ?? '');
  const held = new Set(all.filter((s) => !agentOf(s)).map((s) => lookOf(s)?.head));
  all.forEach((s, i) => {
    if (agentOf(s) || lookOf(s) !== null) return;
    const l: AgentLook = LOOKS.people.find((p) => !held.has(p.head)) ?? LOOKS.people[i % LOOKS.people.length];
    held.add(l.head);
    s.settings.look = textOf(l);
  });
  for (const s of all) {
    const of = agentOf(s);
    if (of) s.settings.look = of.settings.look;
  }
}
