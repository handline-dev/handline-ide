// The words every surface names what waits for the founder by: the count's name and each need, one and many, in the daemon's order.
import type { RequestsViewRow } from '@handline/client';

export type Need = Exclude<RequestsViewRow['need'], 'alert'>;
export type ByNeed = Record<Need, number>;

export const YOUR_TURN = 'Your turn';

const WORDS: [Need, string, string][] = [
  ['approval', 'approval', 'approvals'],
  ['decision', 'decision', 'decisions'],
  ['question', 'question', 'questions'],
  ['permission', 'permission', 'permissions'],
  ['proposal', 'proposal', 'proposals'],
  ['review', 'review', 'reviews'],
];

export const noNeeds = (): ByNeed => ({ approval: 0, decision: 0, question: 0, permission: 0, proposal: 0, review: 0 });

/** Each need with a count, as `3 approvals`, in order; none for a need with 0. */
export const needParts = (by: ByNeed): string[] =>
  WORDS.flatMap(([n, one, many]) => (by[n] ? [`${by[n]} ${by[n] === 1 ? one : many}`] : []));

/** Several clusters' counts summed. */
export function sumNeeds(all: readonly ByNeed[]): ByNeed {
  const out = noNeeds();
  for (const by of all) for (const [n] of WORDS) out[n] += by[n];
  return out;
}
