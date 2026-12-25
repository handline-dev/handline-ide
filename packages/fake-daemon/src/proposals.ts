// proposals and the team: proposal.list, proposal.decide, proposal.apply_now, proposal.withdraw, team.get. Tests put proposals in with `script.proposals.raise`.
import type { Actor, HangPlace, Proposal } from '@handline/contract';
import { AGENTS } from '#src/fixtures.ts';
import { badRequest, Failure, invalidParams, refused, settled } from '#src/errors.ts';
import { Later, viewerOf } from '#src/conn.ts';
import type { Call } from '#src/handlers.ts';
import type { Host } from '#src/script.ts';
import { newSession, view, type Session } from '#src/session.ts';
import { identOf, OWNER, PEOPLE } from '#src/names.ts';
import { proposalNotice } from '#src/notices.ts';
import { refuseApprove, SECRET_ASK_HANDLERS, withKept } from '#src/secret-asks.ts';
import { HANG_PLACE_CHANGED } from '#src/officehang.ts';
import { closeWindow, proposalRun, runEvidence } from '#src/runwindows.ts';

const WAITING = new Set(['open']);
/** A run window's session: no agent's, as the window is the person's. */
const RUN_FX = {
  name: '(run)',
  role: '',
  model: '',
  effort: '',
  state: 'idle',
  account: null,
  task: null,
  worktree: '~',
  branch: '',
  session: null,
};
/** A proposal as its events carry it: without its changes, whole file texts, which are proposal.list's alone. */
const told = ({ changes: _, ...p }: Proposal): Proposal => p;
export const preferenceRecipient = (p: Proposal): string | undefined => (p.kind === 'preferences' ? p.agent : undefined);
const digest = (p: Proposal) => `d:${p.id}:${p.diff.length}:${p.reason ?? ''}`;
const withApprovalNote = (text: string, note?: string) => (note ? `${text}\n\nOwner's note: ${note}` : text);

export class FakeProposals {
  readonly proposals: Proposal[] = [];
  /** Approving a proposal in this set fails to apply: it stays open with this error and the call is refused with it. */
  readonly failApply = new Map<number, string>();
  private host: Host;
  private shells: Map<string, Session>;
  private rulesText = new Map<string, string>();
  constructor(host: Host, shells: Map<string, Session>) {
    this.host = host;
    this.shells = shells;
  }
  /** A proposal an agent raised: stored open and announced on the proposals topic. */
  raise(p: Partial<Proposal> & { id: number; title: string; diff: string }, seedNoticeCount?: number): Proposal {
    if (this.proposals.some((x) => x.id === p.id)) throw new Error(`proposal ${p.id} is already raised`);
    const full: Proposal = {
      agent: 'handline.x',
      state: 'open',
      created: this.host.iso(),
      subject: '',
      ...(p.kind !== 'preferences' && { requested_by: AGENTS[1].name }),
      ...p,
    };
    full.subject ||= digest(full);
    if (full.kind === 'preferences' && !full.changes) full.changes = [{ kind: 'preferences', agent: full.agent, diff: full.diff }];
    this.proposals.push(full);
    this.emitProposal('proposal.raised', this.view(full));
    const id = String(full.id);
    const item = {
      kind: 'proposal',
      id,
      task: full.task ?? null,
      agent: full.kind === 'preferences' ? full.agent : (full.requested_by ?? full.agent),
      need: 'proposal',
      title: full.title,
      since: full.created,
    };
    const notice = full.state === 'open' ? proposalNotice(full) : undefined;
    this.host.emit('for_you', 'for_you.opened', {
      recipient: preferenceRecipient(full),
      title: full.title,
      data: {
        kind: 'proposal',
        id,
        item,
        ...(notice && { notice }),
        // After startup, carryRequests fills in the count from Requests.
        ...(seedNoticeCount !== undefined && { count: seedNoticeCount }),
      },
    });
    return full;
  }
  private emitProposal(type: 'proposal.raised' | 'proposal.settled', p: Proposal) {
    const recipient = preferenceRecipient(p);
    this.host.emit('proposals', type, {
      agent: p.agent,
      recipient,
      ...(recipient !== undefined && { target: { screen: 'proposals', id: String(p.id) } }),
      title: p.title,
      data: { proposal: told(p) },
    });
  }
  settle({
    p,
    state,
    error = null,
    note,
    images,
  }: {
    p: Proposal;
    state: string;
    error?: string | null;
    note?: string;
    images?: string[];
  }) {
    const wasOpen = WAITING.has(p.state);
    if (state === 'approved' || state === 'rejected') this.settleContext(p, state === 'approved');
    if (state === 'withdrawn') p.changes?.forEach((change) => delete change.before);
    p.state = state;
    p.error = error;
    if (note) p.note = note;
    if (images?.length) p.images = images;
    p.settled = this.host.iso();
    this.emitProposal('proposal.settled', p);
    // Out of the founder's waiting rows, as the daemon's watcher tells it.
    if (!WAITING.has(state))
      this.host.emit('for_you', 'for_you.closed', {
        recipient: preferenceRecipient(p),
        title: p.title,
        data: { kind: 'proposal', id: String(p.id), ...(wasOpen && { withdraw: `proposal:${p.id}` }) },
      });
  }
  /** Run proposal p was answered or withdrawn: the turn it put on its task comes off and the task goes back to its agent, as the daemon. */
  endRunTurn(p: Proposal, text = ''): boolean {
    if (p.kind !== 'run' || !p.task) return false;
    const agent = this.host.tasks.endRunTurn(p.task, p.id);
    if (agent && text) this.host.boardSay(agent, text);
    return agent !== undefined;
  }
  tellProposer(p: Proposal, text: string, note?: string): void {
    if (note && p.requested_by && this.host.sessions().has(p.requested_by))
      this.host.boardSay(p.requested_by, withApprovalNote(`proposal ${runEvidence(p.id)} ${text}`, note));
  }
  approved(p: Proposal, note?: string): void {
    this.settle({ p, state: 'approved', note });
    const said = p.kind === 'run' && p.run ? this.startRun(p, p.run) : 'Decided.';
    const text = `T${p.task} is your turn again: <@${OWNER}> allowed your run proposal ${runEvidence(p.id)} (${said}); its end comes to you`;
    if (!this.endRunTurn(p, withApprovalNote(text, note))) this.tellProposer(p, `applied: ${said}`, note);
  }
  /** Makes what approving `p` changes, as far as the fake does: why it cannot be made, or null. */
  apply(p: Proposal, place?: HangPlace, grant?: 'once' | 'always'): string | null {
    const failed = this.failApply.get(p.id);
    if (failed !== undefined) return failed;
    // Always goes on the workspace's list; once is the asking agent's next session alone, on no list.
    if (p.sandbox && grant === 'always' && p.requested_by) this.host.keepSandboxAlways(p.requested_by, p.sandbox);
    return p.kind === 'hang' ? this.host.hang(p, place) : null;
  }
  view(p: Proposal): Proposal {
    if (p.kind === 'hang') return this.host.previewHang(p);
    if (WAITING.has(p.state) || p.state === 'applying') {
      return { ...p, changes: p.changes?.map((change) => this.contextChange(change)) };
    }
    return p;
  }

  private contextChange(change: NonNullable<Proposal['changes']>[number], applyBy?: string) {
    const { kind, agent, file, after } = change;
    if (kind !== 'context' || (file !== 'rules' && file !== 'role' && file !== 'base')) return change;
    if (!this.host.sessions().has(agent)) return { ...change, before: undefined };
    const baseline = change.before ?? '';
    if (file === 'rules') {
      const workspace = identOf(agent).workspace;
      const before = this.rulesText.get(workspace) ?? baseline;
      if (applyBy !== undefined && after !== undefined) this.rulesText.set(workspace, after);
      return { ...change, before };
    }
    const before = this.host.context.texts.get(agent)?.[file]?.text ?? baseline;
    if (applyBy !== undefined && after !== undefined) this.host.context.keep(agent, { [file]: after }, applyBy);
    return { ...change, before };
  }

  private settleContext(p: Proposal, approved: boolean) {
    if (p.changes) p.changes = p.changes.map((change) => this.contextChange(change, approved ? (p.requested_by ?? '') : undefined));
  }
  /** An approve whose apply failed: open again with the sentence, nothing settled. */
  notApplied(p: Proposal, why: string) {
    const recipient = preferenceRecipient(p);
    if (recipient !== undefined && p.error === why) return;
    p.error = why;
    p.settled = null;
    this.emitProposal('proposal.settled', this.view(p));
    if (recipient !== undefined) this.host.emit('for_you', 'for_you.changed', { recipient });
  }
  /** The start an approved proposal's agent was waiting for went through: its follow_up goes. False when none waited on `agent`. */
  started(agent: string): boolean {
    const p = this.proposals.find((x) => x.follow_up?.agent === agent);
    if (!p) return false;
    delete p.follow_up;
    this.emitProposal('proposal.settled', p);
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
  /** agent.rename: its name changes, its key stays; a running turn is not waited on. */
  rename(s: Session, to: string, actor: Actor): void {
    s.renamed = to;
    this.host.emit('agents', 'agent.changed', {
      agent: s.fx.name,
      actor,
      data: view(s, this.host.tasks) as unknown as Record<string, unknown>,
    });
  }
  /** An allowed command runs in its own window, which shows the command and waits at a prompt, as one that asks for a password. */
  startRun(p: Proposal, run: NonNullable<Proposal['run']>): string {
    const terminal = `%prun${p.id}`;
    this.shells.set(terminal, {
      ...newSession(RUN_FX, this.host.iso()),
      ...{ handle: terminal, lines: [`$ ${run.command}`, 'Password:'], hasTerminal: true, open: false },
    });
    p.run = { ...run, state: 'running', terminal, started: this.host.iso() };
    this.shells.get(terminal)!.run = proposalRun(p, this.host.iso()) ?? undefined;
    return `its command runs in window ${terminal}; you are told how it ends`;
  }
  /** proposal.stop: the run's window is closed and the run ends stopped. */
  stop(p: Proposal, run: NonNullable<Proposal['run']>): void {
    if (run.terminal) closeWindow(this.host, this.shells, run.terminal);
    p.run = { ...run, state: 'stopped', ended: this.host.iso() };
    this.emitProposal('proposal.settled', p);
  }
  visibleTo(person: string): Proposal[] {
    return this.proposals.filter((p) => p.kind !== 'preferences' || (person !== '' && p.agent === person));
  }

  find(id: unknown, person?: string): Proposal {
    const p = (person === undefined ? this.proposals : this.visibleTo(person)).find((x) => x.id === id);
    if (!p) throw new Failure('not_found', 'no such proposal', { what: 'proposal' });
    return p;
  }
}

/** Words no agent may be named, as the daemon's name check keeps them. */
const RESERVED = ['human', 'me', 'all', 'everyone', 'sys', 'gate'];

/** The name an agent goes by in its workspace, and that workspace. */
function nameOf(s: Session): { name: string; workspace: string } {
  const { name, workspace } = identOf(s.fx.name);
  return { name: s.renamed ?? name, workspace };
}

const gate = (g: string, msg: string, proposal: Proposal) => new Failure('refused', msg, { reason: msg, gate: g, proposal });
/** As the daemon: the proposal stands at its state, and `asked` is the end the call wanted (an approve of an applying one is the same end). */
const settledAt = (prop: Proposal, asked: string) =>
  settled({ outcome: prop.state, same: prop.state === asked || (asked === 'approved' && prop.state === 'applying') }, { proposal: prop });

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
    if (v !== 'save' && v !== 'force') throw badRequest(`worktrees: <@${agent}> is save or force, not ${String(v)}`, 'worktrees');
    if (!retired.has(agent)) throw badRequest(`worktrees: <@${agent}> is not retired by this proposal`, 'worktrees');
  }
}

function checkedHangPlace(value: unknown, decision: string, kind: Proposal['kind']): HangPlace | undefined {
  if (value == null) return undefined;
  if (decision === 'approve' && kind === 'hang' && typeof value === 'object' && !Array.isArray(value)) {
    const { piece = '', generation = '', stand = '', at } = value as Record<string, unknown>;
    const named = typeof piece === 'string' && piece !== '' && typeof generation === 'string' && generation !== '';
    const noStand = (stand === '' || stand === null) && (at == null || (Array.isArray(at) && at.length === 0));
    if (named && noStand) {
      return { piece, generation };
    }
    const noPiece = (piece === '' || piece === null) && (generation === '' || generation === null);
    const supportedStand = stand === 'screen' || stand === 'easel' || stand === 'board';
    const square =
      Array.isArray(at) &&
      at.length === 2 &&
      at.every(
        (coordinate) => typeof coordinate === 'number' && Number.isInteger(coordinate) && coordinate >= -(2 ** 63) && coordinate < 2 ** 63,
      );
    if (noPiece && supportedStand && square) {
      return { stand, at };
    }
  }
  throw invalidParams('hang_place is a piece or a stand and square shown for this hang approval', 'hang_place');
}

/** proposal.decide's grant: once or always, required for the approve of a sandbox ask and refused anywhere else. */
function checkedGrant(value: unknown, decision: unknown, prop: Proposal): 'once' | 'always' | undefined {
  const ask = decision === 'approve' && prop.sandbox !== undefined;
  if (value === undefined || value === null) {
    if (ask) throw invalidParams('a sandbox ask is allowed once or always: name grant', 'grant');
    return undefined;
  }
  if (ask && (value === 'once' || value === 'always')) return value;
  throw invalidParams('grant is once or always, for the approve of a sandbox ask', 'grant');
}

export const PROPOSAL_HANDLERS: Record<string, (h: Call) => unknown> = {
  'proposal.list': ({ c, p: { state }, script: { proposals, sessions } }) => {
    if (state !== undefined && typeof state !== 'string') throw invalidParams('state is text', 'state');
    return {
      proposals: proposals
        .visibleTo(viewerOf(c))
        .filter((proposal) => !state || proposal.state === state)
        .map((proposal) => withKept(sessions, proposals.view(proposal))),
    };
  },
  'proposal.decide': (h) => {
    const { c, p, script } = h;
    const book = script.proposals;
    if (p.decision !== 'approve' && p.decision !== 'reject' && p.decision !== 'skip')
      throw badRequest('decision is approve, reject or skip', 'decision');
    if (p.note != null && typeof p.note !== 'string') throw badRequest('note is text', 'note');
    if (p.images != null && !(Array.isArray(p.images) && p.images.length <= 8 && p.images.every((id) => /^[0-9a-f]{16}$/.test(String(id)))))
      throw badRequest('images are up to 8 attachment ids', 'images');
    // As the daemon: an approve names the subject the list showed (checked before the state), a reject needs nothing more.
    if (p.subject != null && typeof p.subject !== 'string') throw badRequest('subject is the digest proposal.list showed', 'subject');
    const prop = book.find(p.proposal, viewerOf(c));
    if (p.decision === 'approve' && !p.subject) throw badRequest('an approve names the subject proposal.list showed', 'subject');
    if (p.decision === 'skip' && prop.kind !== 'pull_request') throw badRequest('only a pull request is skipped', 'decision');
    if (!WAITING.has(prop.state))
      throw settledAt(prop, { approve: 'approved', reject: 'rejected', skip: 'skipped' }[p.decision as string]!);
    if (p.decision === 'approve') refuseApprove(prop);
    if (p.decision === 'approve' && prop.kind === 'secret')
      return SECRET_ASK_HANDLERS['proposal.secret_save']({ ...h, p: { proposal: p.proposal, subject: p.subject, values: {} } });
    checkWorktrees(p.worktrees, prop);
    if (p.decision === 'approve' && p.subject !== prop.subject)
      throw gate('proposal_changed', `proposal ${prop.id} changed after you read it: read it again before approving`, book.view(prop));
    const hangPlace = checkedHangPlace(p.hang_place, p.decision, prop.kind);
    const grant = checkedGrant(p.grant, p.decision, prop);
    const note = p.note?.trim().replace(/\n/g, ' ');
    if (p.decision === 'skip') {
      book.settle({ p: prop, state: 'skipped' });
    } else if (p.decision === 'reject') {
      book.settle({ p: prop, state: 'rejected', error: null, note, images: p.images as string[] | undefined });
      book.endRunTurn(prop);
    } else {
      const why = book.apply(prop, hangPlace, grant);
      if (why !== null) {
        // As the daemon: nothing changed, so the proposal is open again with the sentence, and the call is refused with it.
        book.notApplied(prop, why);
        book.tellProposer(prop, `was allowed but not applied, so it waits for the owner again: ${why}`, note);
        if (why === HANG_PLACE_CHANGED) throw gate('proposal_changed', why, book.view(prop));
        throw new Failure('refused', why, { reason: why });
      }
      book.approved(prop, note);
    }
    return script.accepted(prop.kind === 'preferences' && p.decision === 'approve' ? 'Preferences updated.' : 'Decided.');
  },
  // An applying proposal is applied at once: the turn it waited on is ended, so it settles approved and the wait is gone.
  'proposal.apply_now': (h) => {
    const { c, p, script } = h;
    const prop = script.proposals.find(p.proposal, viewerOf(c));
    if (prop.state !== 'applying') throw settledAt(prop, 'applied');
    script.proposals.ended(prop, { applied: true });
    return script.accepted('Applied.');
  },
  'proposal.stop': ({ p, c, script }) => {
    const prop = script.proposals.find(p.proposal, viewerOf(c));
    if (c.caller.key !== OWNER) throw refused({ gate: 'role', reason: "a proposal's command is the founder's to stop" });
    if (prop.kind !== 'run' || !prop.run)
      throw refused({ gate: 'state', reason: `proposal ${prop.id} is not a run: there is no command to stop` });
    if (prop.run.state !== 'running') throw settled({ outcome: prop.run.state ?? 'ended', same: prop.run.state === 'stopped' });
    const { terminal } = prop.run;
    script.proposals.stop(prop, prop.run);
    return script.accepted(`proposal ${prop.id}: window ${terminal ?? ''} closed`);
  },
  'agent.rename': ({ p, actor, script, agent }) => {
    const s = agent();
    const to = typeof p.to === 'string' ? p.to.trim() : '';
    const from = s.fx.view?.hired_from;
    if (from) throw refused({ gate: 'state', reason: `<@${s.fx.name}> is a seat lent from <@${from}>: rename that agent, not the seat.` });
    const { name, workspace } = nameOf(s);
    if (to === name) return script.accepted(`<@${s.fx.name}> is named ${to} already.`);
    if (!/^[a-z][a-z0-9-]{0,31}$/.test(to) || /^[pwacd][0-9]+$/.test(to) || RESERVED.includes(to))
      throw refused({ gate: 'state', reason: `${to || 'an empty name'} is not a free name: a lowercase word of letters, digits and -` });
    const others = [...script.sessions.values()].filter((o) => o !== s).map(nameOf);
    if (others.some((o) => o.workspace === workspace && o.name === to))
      throw refused({ gate: 'state', reason: `${to} is taken in its workspace` });
    script.proposals.rename(s, to, actor);
    return script.accepted(`<@${s.fx.name}> is now named ${to}.`);
  },
  'proposal.withdraw': (h) => {
    const { c, p, script } = h;
    const prop = script.proposals.find(p.proposal, viewerOf(c));
    if (prop.kind === 'preferences' && c.role !== 'owner' && c.caller.key !== prop.requested_by)
      throw refused({ gate: 'role', reason: 'Only the owner may withdraw this preferences proposal.' });
    if (prop.state === 'applying') script.proposals.ended(prop, { applied: false });
    else if (!WAITING.has(prop.state)) throw settledAt(prop, 'withdrawn');
    else script.proposals.settle({ p: prop, state: 'withdrawn' });
    script.proposals.endRunTurn(prop);
    return script.accepted('Withdrawn.');
  },
};

/** team.get as the app reads it: every agent with its role, the people, and no other workspaces. */
export function teamOf(sessions: Session[]) {
  const agents = sessions.map((s) => ({
    key: s.fx.name,
    name: nameOf(s).name,
    role: s.fx.role,
  }));
  return { agents, people: PEOPLE.map((p) => ({ key: p.key, name: p.display_name })), workspaces: [] };
}
