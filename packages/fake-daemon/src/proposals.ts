// proposals and the team: proposal.list, proposal.decide, proposal.apply_now, proposal.withdraw, team.get. Tests put proposals in with `script.proposals.raise`.
import type { Proposal } from '@handline/contract';
import { badRequest, Failure, refused } from '#src/errors.ts';
import { Later } from '#src/conn.ts';
import type { Call } from '#src/handlers.ts';
import type { Host } from '#src/script.ts';
import type { Session } from '#src/session.ts';

const WAITING = new Set(['open']);
const digest = (p: Proposal) => `d:${p.id}:${p.diff.length}:${p.reason ?? ''}`;

export class FakeProposals {
  readonly proposals: Proposal[] = [];
  /** Approving a proposal in this set fails to apply: it stays open with this error and the call is refused with it. */
  readonly failApply = new Map<number, string>();
  private host: Host;
  constructor(host: Host) {
    this.host = host;
  }
  /** A proposal an agent raised: stored open and announced on the proposals topic. */
  raise(p: Partial<Proposal> & { id: number; title: string; diff: string }): Proposal {
    const full: Proposal = {
      agent: 'handline.x',
      state: 'open',
      created: this.host.iso(),
      subject: '',
      requested_by: 'handline.architect',
      ...p,
    };
    full.subject ||= digest(full);
    this.proposals.push(full);
    this.host.emit('proposals', 'proposal.raised', { agent: full.agent, title: full.title, data: { proposal: full } });
    this.host.emit('for_you', 'for_you.opened', { title: full.title, data: { kind: 'proposal', id: String(full.id) } });
    return full;
  }
  settle({ p, state, error = null, note }: { p: Proposal; state: string; error?: string | null; note?: string }) {
    p.state = state;
    p.error = error;
    if (note) p.note = note;
    p.settled = this.host.iso();
    this.host.emit('proposals', 'proposal.settled', { agent: p.agent, title: p.title, data: { proposal: p } });
    // Out of the founder's waiting rows, as the daemon's watcher tells it.
    if (!WAITING.has(state)) this.host.emit('for_you', 'for_you.closed', { title: p.title, data: { kind: 'proposal', id: String(p.id) } });
  }
  /** An approve whose apply failed: open again with the sentence, nothing settled. */
  notApplied(p: Proposal, why: string) {
    p.error = why;
    p.settled = null;
    this.host.emit('proposals', 'proposal.settled', { agent: p.agent, title: p.title, data: { proposal: p } });
  }
  /** The start an approved proposal's agent was waiting for went through: its follow_up goes. False when none waited on `agent`. */
  started(agent: string): boolean {
    const p = this.proposals.find((x) => x.follow_up?.agent === agent);
    if (!p) return false;
    delete p.follow_up;
    this.host.emit('proposals', 'proposal.settled', { agent: p.agent, title: p.title, data: { proposal: p } });
    return true;
  }
  /** Calls waiting on a held change, by proposal id: told how it ended. */
  private held = new Map<number, (applied: boolean) => void>();
  /** The founder's change held for `waiting`'s running turns, as the daemon holds a retire or a workspace delete: an applying proposal,
   * and the call's answer once proposal.apply_now applies it (`apply` runs then) or proposal.withdraw takes it back. */
  hold({ title, agent, waiting, apply }: { title: string; agent: string; waiting: string[]; apply: () => unknown }): Later {
    const id = 9000 + this.proposals.length;
    const diff = title;
    this.raise({
      id,
      kind: 'retire',
      agent,
      title,
      diff,
      state: 'applying',
      waiting_on: waiting,
      waiting_since: this.host.iso(),
      requested_by: 'human',
    });
    return new Later(
      new Promise((resolve, reject) =>
        this.held.set(id, (applied) =>
          applied
            ? resolve(Promise.resolve().then(apply))
            : reject(refused({ gate: 'state', reason: `proposal ${id} was withdrawn, so nothing was changed` })),
        ),
      ),
    );
  }
  /** A held change ended: its waiting call is answered. */
  ended(p: Proposal, { applied }: { applied: boolean }) {
    delete p.waiting_on;
    delete p.waiting_since;
    this.settle({ p, state: applied ? 'approved' : 'withdrawn' });
    const tell = this.held.get(p.id);
    this.held.delete(p.id);
    tell?.(applied);
  }
  find(id: unknown): Proposal {
    const p = this.proposals.find((x) => x.id === id);
    if (!p) throw new Failure('not_found', 'no such proposal', { what: 'proposal' });
    return p;
  }
}

const gate = (g: string, msg: string, proposal: Proposal) => new Failure('refused', msg, { reason: msg, gate: g, proposal });

/** As the daemon: `worktrees` answers save or force for agents a retire step names, else bad_request on the field. */
function checkWorktrees(w: unknown, prop: Proposal) {
  if (w == null) return;
  const retired = new Set(
    (prop.changes?.length ? prop.changes : [{ kind: prop.kind ?? '', agent: prop.agent }])
      .filter((c) => c.kind === 'retire')
      .map((c) => c.agent),
  );
  if (typeof w !== 'object' || Array.isArray(w)) throw badRequest('worktrees maps a retired agent to save or force', 'worktrees');
  for (const [agent, v] of Object.entries(w)) {
    if (v !== 'save' && v !== 'force') throw badRequest(`worktrees: ${agent} is save or force, not ${String(v)}`, 'worktrees');
    if (!retired.has(agent)) throw badRequest(`worktrees: ${agent} is not retired by this proposal`, 'worktrees');
  }
}

export const PROPOSAL_HANDLERS: Record<string, (h: Call) => unknown> = {
  'proposal.list': (h) => ({ proposals: h.script.proposals.proposals }),
  'proposal.decide': (h) => {
    const { p, script } = h;
    const book = script.proposals;
    const prop = book.find(p.proposal);
    if (p.decision !== 'approve' && p.decision !== 'reject') throw badRequest('decision is approve or reject', 'decision');
    // As the daemon: an approve names the subject the list showed (checked before the state), a reject needs nothing more.
    if (p.subject != null && typeof p.subject !== 'string') throw badRequest('subject is the digest proposal.list showed', 'subject');
    if (p.decision === 'approve' && !p.subject) throw badRequest('an approve names the subject proposal.list showed', 'subject');
    if (!WAITING.has(prop.state)) throw gate('proposal_settled', `the proposal is already ${prop.state}`, prop);
    checkWorktrees(p.worktrees, prop);
    if (p.decision === 'approve' && p.subject !== prop.subject)
      throw gate('proposal_changed', 'the proposal changed after you read it', prop);
    const note = typeof p.note === 'string' && p.note.trim() ? p.note : undefined;
    if (p.decision === 'reject') book.settle({ p: prop, state: 'rejected', error: null, note });
    else if (book.failApply.has(prop.id)) {
      // As the daemon: nothing changed, so the proposal is open again with the sentence, and the call is refused with it.
      const why = book.failApply.get(prop.id) ?? '';
      book.notApplied(prop, why);
      throw new Failure('refused', why, { reason: why });
    } else book.settle({ p: prop, state: 'approved', error: null, note });
    return script.accepted('Decided.');
  },
  // An applying proposal is applied at once: the turn it waited on is ended, so it settles approved and the wait is gone.
  'proposal.apply_now': (h) => {
    const { p, script } = h;
    const prop = script.proposals.find(p.proposal);
    if (prop.state !== 'applying') throw gate('proposal_settled', `the proposal is ${prop.state}, not waiting to be applied`, prop);
    script.proposals.ended(prop, { applied: true });
    return script.accepted('Applied.');
  },
  'proposal.withdraw': (h) => {
    const { p, script } = h;
    const prop = script.proposals.find(p.proposal);
    if (prop.state === 'applying') script.proposals.ended(prop, { applied: false });
    else if (!WAITING.has(prop.state)) throw gate('proposal_settled', `the proposal is already ${prop.state}`, prop);
    else script.proposals.settle({ p: prop, state: 'withdrawn' });
    return script.accepted('Withdrawn.');
  },
};

/** team.get as the app reads it: every agent with its role, the owner, and no other workspaces. The fake names
 * agents by their name, so an agent's key is its name. */
export function teamOf(sessions: Session[]) {
  const agents = sessions.map((s) => ({
    key: s.fx.name,
    name: s.fx.name,
    role: s.fx.role,
  }));
  return { agents, people: [{ key: 'p1', name: 'human' }], workspaces: [] };
}
