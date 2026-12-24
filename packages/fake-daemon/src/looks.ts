// Each agent's look, kept as its look setting (head/top/bottom, then /kind for a top other than the sweater, then /skin for a skin other than the head's own; "" none yet), as the live daemon's AssignLooks gives it.
import { LOOKS, type AgentLook } from '@handline/contract';
import type { Session } from '#src/session.ts';

const textOf = ({ head, top, bottom }: AgentLook) => `${head}/${top}/${bottom}`;

/** What a look that is not one is refused with. */
export const LOOK_RULE = 'look must be <head>/<top>/<bottom>[/<kind>][/<skin>]';

/** A look from its setting's text; null for none. */
export function lookIn(text: string): AgentLook | null {
  const [head, top, bottom, ...rest] = text.split('/');
  const known = (part: 'head' | 'top' | 'bottom', v: string) => LOOKS.people.some((p) => p[part] === v);
  const oneOf = (names: readonly string[]) => (names.includes(rest[0]) ? rest.shift() : undefined);
  const [kind, skin] = [oneOf(LOOKS.kinds), oneOf(LOOKS.skins)];
  if (rest.length || !known('head', head) || !known('bottom', bottom)) return null;
  if (!known('top', top) && !(LOOKS.tops as readonly string[]).includes(top)) return null;
  return { head, top, bottom, ...(kind && { kind }), ...(skin && { skin }) };
}

/** What a person's look that is not one is refused with. */
export const PERSON_LOOK_RULE = "This look can't be kept: this version doesn't have that head or colour.";

/** A person's look from its text: an agent's, or `own/<top>/<bottom>`, the person's own figure; null for none. */
export function personLookIn(text: string): AgentLook | null {
  const [head, top, bottom, ...rest] = text.split('/');
  if (head !== 'own') return lookIn(text);
  const known = (part: 'top' | 'bottom', v: string) => LOOKS.people.some((p) => p[part] === v);
  if (rest.length || !known('bottom', bottom)) return null;
  return known('top', top) || (LOOKS.tops as readonly string[]).includes(top) ? { head, top, bottom } : null;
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
