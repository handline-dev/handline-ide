// What each agent is drawn as, apart from the 3D room, so any screen can draw an agent's face cheaply.
import type { AgentLook } from '@handline/client';
import { PEOPLE } from '#src/town/figures.gen.ts';

/** A person's speech bubble, and the same bubble in blue with three dots: one with messages to the founder unread. */
export const BUBBLE = `${import.meta.env.BASE_URL}town/bubble.png`;
export const MAIL_BUBBLE = `${import.meta.env.BASE_URL}town/mail.png`;
/** How tall a walking person stands on the founder's sheets (look.ts), in sheet pixels: a sheet without its own `tall` is drawn to it. */
export const SHEET = { walk: 183 } as const;

export const hashOf = (key: string) => [...key].reduce((n, ch) => (n * 31 + ch.charCodeAt(0)) >>> 0, 7);

const AT = new Map(PEOPLE.map((p, i) => [p.head, i]));
/** Which of the people look `look`'s head is of; the first for a head not known here. */
export const headOf = (look: AgentLook): number => AT.get(look.head) ?? 0;

/** The founder's own figure, drawn in its own clothes: a head only the founder has, and the colours nearest them, which leave them as drawn. */
export const OWN: AgentLook = { head: 'own', top: 'navy', bottom: 'charcoal' };

/** `look` as one word, as its setting keeps it: its kind of top last, unless it is the sweater. */
export const lookKey = ({ head, top, bottom, kind }: AgentLook) => `${head}/${top}/${bottom}${kind ? `/${kind}` : ''}`;

/** What an agent is drawn as: the look its daemon keeps for it; with none yet, or one not known here (a joined cluster's on another version), a person by its key. */
export function lookOf({ key, look }: { key: string; look?: AgentLook }): AgentLook {
  return look && AT.has(look.head) ? look : PEOPLE[hashOf(key) % PEOPLE.length];
}

/** Each agent's look by its key, as lookOf says. */
export const looksOf = (agents: readonly { key: string; look?: AgentLook }[]): Map<string, AgentLook> =>
  new Map(agents.map((a) => [a.key, lookOf(a)]));
