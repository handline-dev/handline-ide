// How the Mac in front of the person is used, the question before a change of it moves agents, and the count of what waits on its Standby.
import type { Methods } from '@handline/client';

export const MAC_MODES = [
  { value: 'standby', word: 'Standby', note: 'No work on this Mac' },
  { value: 'together', word: 'Together', note: 'Works when the others are full' },
  { value: 'solo', word: 'Solo', note: 'All work on this Mac' },
] as const;

export type MacMode = (typeof MAC_MODES)[number]['value'];

type Move = Methods['node.own_tasks_preview']['result']['moves'][number];

const agents = (n: number) => `${n} ${n === 1 ? 'agent' : 'agents'}`;

const listed = (names: readonly string[]) => (names.length > 1 ? `${names.slice(0, -1).join(', ')} and ${names.at(-1)}` : (names[0] ?? ''));

/** The question for the moves a change makes; null where nobody has anywhere to go. */
export function modeAskOf(o: {
  moves: readonly Move[];
  working: (agent: string) => boolean;
  device: (node: string) => string;
  /** Agents that stay on this Mac because the person picked it for them, by name. */
  stay: { names: readonly string[]; on: string };
}) {
  const moves = o.moves.flatMap((m) => (m.to === null ? [] : [{ agent: m.agent, to: m.to }]));
  if (!moves.length) return null;
  const to = new Map<string, number>();
  for (const move of moves) to.set(move.to, (to.get(move.to) ?? 0) + 1);
  const turns = moves.filter((m) => o.working(m.agent)).length;
  const idle = moves.length - turns;
  const one = to.size === 1 ? o.device(moves[0].to) : null;
  const bullets = [
    one ? null : [...to].map(([node, n]) => `${n} to ${o.device(node)}`).join(', '),
    turns ? `${turns} ${turns === 1 ? 'is' : 'are'} in a turn. Move now stops ${turns === 1 ? 'it' : 'them'} with a handoff` : null,
    idle ? `${idle} idle ${idle === 1 ? 'one moves' : 'ones move'} at once` : null,
    o.stay.names.length
      ? `${listed(o.stay.names)} ${o.stay.names.length === 1 ? 'stays' : 'stay'}, ${o.stay.on} is picked for ${o.stay.names.length === 1 ? 'it' : 'them'}`
      : null,
    'Edits not committed come along when possible',
  ].filter((line): line is string => line !== null);
  return { title: `Move ${agents(moves.length)}${one ? ` to ${one}` : ''}?`, bullets, moves, turns };
}

/** The bottom bar's line: the tasks that wait on this Mac's Standby. */
export const standbyCountLine = (n: number) => `${n} ${n === 1 ? 'task waits' : 'tasks wait'} · on Standby`;
