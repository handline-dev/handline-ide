// An agent's call of a write the daemon keeps for the owner (x-asks): a call proposal, and the call made as the owner's when it is approved.
import type { Actor, Proposal } from '@handline/contract';
import type { FakeProposals } from '#src/proposals.ts';

const WAITING = new Set(['open']);

export class AskedCalls {
  private readonly made = new Map<number, { key: string; make: (by: Actor) => void }>();
  private readonly book: FakeProposals;
  constructor(book: FakeProposals) {
    this.book = book;
  }

  /** The call proposal for this call, the one already waiting when the same call was asked. */
  ask({ method, label, key, by, make }: { method: string; label: string; key: string; by: string; make: (by: Actor) => void }): Proposal {
    const same = this.book.proposals.find((p) => WAITING.has(p.state) && this.made.get(p.id)?.key === `${method} ${key}`);
    if (same) return same;
    const id = Math.max(1000, ...this.book.proposals.map((p) => p.id)) + 1;
    const raised = this.book.raise({ id, kind: 'call', agent: by, requested_by: by, title: label, diff: method });
    this.made.set(id, { key: `${method} ${key}`, make });
    return raised;
  }

  /** Makes the call a proposal asked for as `by`: why it cannot be made, or null (also for a proposal that asks no call). */
  apply(p: Proposal, by: Actor): string | null {
    try {
      this.made.get(p.id)?.make(by);
      return null;
    } catch (e) {
      return e instanceof Error ? e.message : String(e);
    }
  }
}
