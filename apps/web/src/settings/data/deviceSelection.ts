import { deviceChoicesOf as choicesOf } from '@handline/app-data';
import type { Methods, Node } from '@handline/client';

type Places = Methods['agent.places']['result'];
type Choice = ReturnType<typeof choicesOf>['own'][number];
export type DeviceSelectionChoice = {
  choice: Choice;
  agents: string[];
  refused: { agent: string; reason: string }[];
  detail: string | null;
};

/** Only sessions the caller can move are offered for selection. */
export function selectableAgents(keys: readonly string[], places: ReadonlyMap<string, Places>): string[] {
  return keys.filter((key) => places.get(key)?.can_move);
}

/** Each destination retains the agents it can take, and the first reason for those it cannot. */
export function deviceSelectionChoices(o: {
  selected: readonly string[];
  places: ReadonlyMap<string, Places>;
  nodes: readonly Node[];
  me: string;
  current: string;
}): DeviceSelectionChoice[] {
  const rows = new Map<string, { choice: Choice; agents: string[]; refused: { agent: string; reason: string }[] }>();
  for (const agent of o.selected) {
    const places = o.places.get(agent);
    if (!places) continue;
    const choices = choicesOf({ at: places.current ?? '', asks: [places], nodes: o.nodes, me: o.me });
    for (const choice of [...choices.shared, ...choices.own]) {
      if (choice.to === o.current) continue;
      const row = rows.get(choice.to) ?? { choice, agents: [], refused: [] };
      if (choice.unavailable) row.refused.push({ agent, reason: choice.unavailable });
      else row.agents.push(agent);
      rows.set(choice.to, row);
    }
  }
  return [...rows.values()].map(({ choice, agents, refused }) => {
    const partial = agents.length < o.selected.length;
    for (const agent of o.selected)
      if (!agents.includes(agent) && !refused.some((item) => item.agent === agent)) refused.push({ agent, reason: 'Unavailable' });
    const reason = refused[0]?.reason ?? 'Unavailable';
    return {
      choice: {
        ...choice,
        current: false,
        unavailable: agents.length ? null : reason,
        offline: !agents.length && reason === 'Offline',
        loginMissing: agents.length ? false : reason === 'Not logged in',
      },
      agents,
      refused,
      detail: partial && agents.length ? `Moves ${agents.length} of ${o.selected.length} · ${reason}` : null,
    };
  });
}
