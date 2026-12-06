// How the town names a joined cluster's houses and people: with `@<cluster>/` in the town, bare inside that cluster (joined.tsx).
import { opensIn, spaceOf, splitSpace } from '#src/connection/clusters.tsx';
import { chatOf } from '#src/layout/kinds.tsx';
import type { House, Person } from '#src/town/model.ts';
import { figuresOf } from '#src/town/sheet.ts';

function rekey(h: House, key: (k: string) => string, cluster: string | undefined): House {
  const people = h.people.map((p): Person => ({ ...p, key: key(p.key) }));
  return {
    ...h,
    key: key(h.key),
    people,
    lead: h.lead && (people[h.people.indexOf(h.lead)] ?? null),
    decisions: h.decisions.map((d) => ({ ...d, id: key(d.id), house: d.house && key(d.house) })),
    cluster,
  };
}

/** Cluster `cluster`'s house as the town names it. */
export const awayHouse = (h: House, cluster: string): House => rekey(h, (k) => spaceOf(cluster, k), cluster);

/** A house as its own cluster names it. */
export const bareHouse = (h: House): House => (h.cluster ? rekey(h, (k) => splitSpace(k).agent, undefined) : h);

/** A person's chat by its key in the town: a joined cluster's carries the cluster. */
export function chatIn(key: string) {
  const { cluster, agent } = splitSpace(key);
  return opensIn(cluster, chatOf(agent));
}

/** Each person's figure, by its key in the town, as its office draws it (from the keys its cluster gives). */
export const facesOf = (h: House): [string, number][] =>
  [...figuresOf(bareHouse(h).people)].map(([key, row]) => [spaceOf(h.cluster ?? '', key), row]);
