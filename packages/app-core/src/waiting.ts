// What waits on the person, as a list draws it: its order, who asks, and the one answer each row is marked with. Pure.
import type { PendingRequest, Proposal, RequestsViewRow } from '@handline/client';
import { YOUR_TURN } from '#src/needs.ts';

/** Several clusters' rows as one list, newest first; one cluster's own keep the daemon's order, which is that. */
export function waitingOrder<T extends { p: Pick<PendingRequest, 'last_at'> }>(clusters: readonly T[][]): T[] {
  const rows = clusters.flat();
  return clusters.length > 1 ? rows.sort((a, b) => b.p.last_at.localeCompare(a.p.last_at)) : rows;
}

/** Who asks, by name: a proposal's asker, else the row's agent; Handline for what the daemon itself raised. */
export function askerName(
  p: Pick<PendingRequest, 'kind' | 'agent'>,
  { proposal, nameOf }: { proposal?: Pick<Proposal, 'requested_by'> | null; nameOf: (key: string) => string },
): string {
  const asker = proposal ? proposal.requested_by : p.kind === 'warning' ? null : p.agent;
  return asker ? nameOf(asker) : 'Handline';
}

/** The answer a row waits for: Approve a finished task, Allow a permission or a proposal, Run a command; any other is the person's turn. */
export function waitingMark(p: Pick<RequestsViewRow, 'need' | 'proposal'>): string {
  if (p.need === 'approval') return 'Approve';
  if (p.need === 'permission') return 'Allow';
  if (p.need === 'proposal') return p.proposal?.kind === 'run' ? 'Run' : 'Allow';
  return YOUR_TURN;
}
