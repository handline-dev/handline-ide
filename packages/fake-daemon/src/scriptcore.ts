import type { EventFields } from '#src/carried.ts';
// The core of what the scripted sessions do: the screen text, the turn script, the prompt and the session lifecycle. The daemon owns
// the connections and the event log; this class reaches them through `Host`.
import type { Actor, Caller, HangPlace, Notifications, Prompt, Proposal, TerminalRun, Timestamp, Topic } from '@handline/contract';
import { FakeProposals } from '#src/proposals.ts';
import type { FakeAgentContext } from '#src/agentcontext.ts';
import type { FakeTasks } from '#src/tasks.ts';
import { BANNER, PROMPT_LINES } from '#src/fixtures.ts';
import { badRequest, invalidParams, refused } from '#src/errors.ts';
import { outputFor, snapshotOf } from '#src/bytes.ts';
import { closeWindow, setRun } from '#src/runwindows.ts';
import { promptTitle } from '#src/promptrows.ts';
import { row, tid, view, visible, type Session, type TaskCounter } from '#src/session.ts';

export interface Host {
  boardSay(agent: string, body: string): number;
  context: FakeAgentContext;
  iso(): Timestamp;
  /** Hangs what an allowed hang proposal asked for in its office: why it cannot, or null. */
  hang(p: Proposal, place?: HangPlace): string | null;
  previewHang(p: Proposal): Proposal;
  /** Puts what a sandbox ask asked for on the list of the workspace its agent is in. */
  keepSandboxAlways(agent: string, entry: NonNullable<Proposal['sandbox']>): void;
  /** The tasks, and the turn a run proposal on one is, which its answer takes off. */
  tasks: TaskCounter & Pick<FakeTasks, 'endRunTurn'>;
  sessions(): Map<string, Session>;
  /** The machine a session opening now runs on. */
  startNode(s: Session): string;
  /** A session's state changed from `from` (it is `s.state` now). */
  moved(s: Session, from: string): void;
  emit(topic: Topic, type: string, f?: EventFields): void;
  /** Sends a terminal notice to every connection attached to the session's terminal. */
  broadcast(s: Session, method: string, params: unknown): void;
  /** Sends a notice to the connections watching in bytes, each with its own seq. */
  broadcastBytes(s: Session, method: 'output' | 'snapshot' | 'run' | 'closed', build: () => object): void;
  /** Whether any connection still has the session's terminal attached. */
  watched(s: Session): boolean;
}
type Who = { caller: Caller };

/** How an answered prompt ended, in the daemon's words; `key` is the option picked, null for typed text. */
export const answerLabel = (prompt: Prompt, key: string | null): string => {
  if (prompt.kind === 'question') return key === 'esc' ? 'Cancelled' : 'Answered';
  if (key === 'always') return 'Allowed always';
  return key === 'allow' || prompt.options.find((o) => o.key === key)?.answer === 'yes' ? 'Allowed' : 'Denied';
};

export class ScriptCore {
  /** The shells shell.open started and shell.close has not ended, by handle. */
  readonly shells = new Map<string, Session>();
  shellCount = 0;
  /** The install windows tools.install opened, by tool: DaemonStatus' install while its shell is open. */
  readonly installs = new Map<string, { terminal: string; ended: boolean }>();
  /** DaemonStatus.github_remote: a workspace folder has a GitHub remote; a test or seed sets it. */
  githubRemote = false;
  readonly proposals: FakeProposals;
  protected host: Host;
  get sessions() {
    return this.host.sessions();
  }
  constructor(host: Host) {
    this.host = host;
    this.proposals = new FakeProposals(host, this.shells);
  }

  boardSay(agent: string, body: string): number {
    return this.host.boardSay(agent, body);
  }

  record({ s, kind, value, actor }: { s: Session; kind: 'text' | 'key'; value: string; actor: string }) {
    s.received.push({ kind, value, actor });
  }

  /** Applies a change to the screen text and sends the changed rows to everyone attached. */
  edit(s: Session, change: () => void): void {
    const before = visible(s);
    change();
    const changed = visible(s).flatMap((text, y) => (text !== before[y] ? [{ y, row: row(text) }] : []));
    if (!changed.length) return;
    this.pushTerminal(s, 'frame', (seq): Notifications['frame'] => ({ terminal: tid(s), seq, full: false, changed, cursor: null }));
    this.host.broadcastBytes(s, 'output', () => ({
      terminal: tid(s),
      data: outputFor(
        s,
        changed.map((c) => c.y),
      ),
    }));
  }
  /** Tells bytes watchers to repaint: the size changed, or (`slow_client`) they fell behind. */
  snapshotBytes(s: Session, reason: 'resize' | 'slow_client'): void {
    this.host.broadcastBytes(s, 'snapshot', () => {
      const { terminal, cols, rows, data, alt_screen, cursor, cursor_visible } = snapshotOf(s, 0, [s.holder]);
      return { terminal, reason, cols, rows, data, alt_screen, cursor, cursor_visible };
    });
  }
  /** With no attach left and nobody holding the input, the size from before the viewers' first resize comes back. */
  lastLeft(s: Session): void {
    if (!s.unheld || s.holder.kind !== 'daemon' || this.host.watched(s)) return;
    [s.cols, s.rows] = s.unheld;
    s.unheld = undefined;
  }
  /** A connection closed: each terminal it watched may have lost its last attach. */
  gone(attached: Map<string, unknown>): void {
    for (const s of this.sessions.values()) if (attached.has(tid(s))) this.lastLeft(s);
  }
  /** A run window's run started or ended. */
  setRun(s: Session, run: TerminalRun): void {
    setRun(this.host, s, run);
  }
  /** Closes a shell's window, telling its bytes attaches; false when there was none. */
  closeShell(handle: string): boolean {
    return closeWindow(this.host, this.shells, handle);
  }
  pushTerminal(s: Session, method: 'frame' | 'resize' | 'marker' | 'holder', build: (seq: number) => object): void {
    const params = build(++s.seq);
    this.host.broadcast(s, method, params);
  }

  setState(s: Session, state: string, actor?: Actor) {
    const from = s.state;
    s.state = state;
    s.since = this.host.iso();
    if (from !== state) this.host.moved(s, from);
    this.host.emit('agents', 'agent.changed', {
      agent: s.fx.name,
      actor,
      data: view(s, this.host.tasks) as unknown as Record<string, unknown>,
    });
  }
  /** Tells the terminal's watchers who holds the input now; the holder notice is the truth a pane follows. */
  holderChanged(s: Session): void {
    this.pushTerminal(s, 'holder', (seq) => ({ terminal: tid(s), seq, holders: [s.holder] }));
  }

  write(s: Session, line: string) {
    this.edit(s, () => {
      s.lines.push(line);
    });
  }

  setComposeLine(s: Session) {
    this.edit(s, () => {
      const line = `> ${s.buffer}`;
      if (s.composing) s.lines[s.lines.length - 1] = line;
      else s.lines.push(line);
      s.composing = true;
    });
  }

  submit(s: Session, actor: Actor) {
    const text = s.buffer;
    if (text) s.unprompted = false; // an empty Enter sends no prompt
    this.edit(s, () => {
      const line = `> ${text}`;
      if (s.composing) s.lines[s.lines.length - 1] = line;
      else s.lines.push(line);
      s.composing = false;
      s.buffer = '';
    });
    if (s.state === 'idle') this.startTurn(s, actor);
  }

  startTurn(s: Session, actor: Actor) {
    this.setState(s, 'running', actor);
    s.queue = [() => this.write(s, '● Thinking…'), () => this.write(s, '● I will push the branch.'), () => this.openPrompt(s)];
  }

  /** What runs after a prompt, by its id, is allowed and its command has run. */
  private readonly allowed = new Map<string, () => void>();

  /** Opens a permission prompt for a command: the push of the agent's branch unless `ask` names another, with its reason; `then` runs
   *  on the agent's script once it is allowed and the command has run. */
  openPrompt(s: Session, ask: { command?: string; reason?: string; then?: () => void } = {}) {
    const command = ask.command ?? `git push origin ${s.fx.branch}`;
    const lines = PROMPT_LINES.map((l) => l.replace('git push origin {branch}', command));
    const prompt: Prompt = {
      id: `p${++s.counter}-${s.fx.name}`,
      agent: s.fx.name,
      kind: 'permission',
      tool: 'Bash',
      command,
      reason: ask.reason ?? null,
      lines,
      since: this.host.iso(),
      options: [
        { key: '1', label: 'Yes', answer: 'yes', highlighted: true },
        { key: '2', label: 'No', answer: 'no' },
      ],
    };
    s.prompt = prompt;
    if (ask.then) this.allowed.set(prompt.id, ask.then);
    for (const l of lines) this.write(s, l);
    this.setState(s, 'waiting');
    this.host.emit('for_you', 'for_you.opened', {
      title: 'Run a command',
      data: { item: { kind: 'prompt', id: prompt.id, agent: s.fx.name, title: promptTitle(prompt), task: null, prompt } },
    });
  }

  /** Closes s's prompt, kept as ended with label and who answered it (null for nobody), and tells that its Requests row is gone. */
  endPrompt(s: Session, label: string, by: string | null) {
    if (!s.prompt) return;
    const { id } = s.prompt;
    this.allowed.delete(id);
    s.ended = { ...s.ended, [id]: { answer_label: label, answer_by: by } };
    s.prompt = null;
    this.host.emit('for_you', 'for_you.closed', { data: { kind: 'prompt', id } });
  }

  /** Answers s's prompt with an option's key, or null for typed text. */
  answer(s: Session, key: string | null, actor: Actor) {
    const label = s.prompt ? answerLabel(s.prompt, key) : 'Denied';
    const command = s.prompt?.command;
    const then = s.prompt && this.allowed.get(s.prompt.id);
    this.endPrompt(s, label, actor.name);
    if (label === 'Answered' || label === 'Cancelled') {
      s.queue = [() => this.setState(s, 'idle')];
    } else if (label !== 'Denied') {
      s.queue = [
        () => {
          this.setState(s, 'running');
          this.write(s, `● Ran ${command ?? 'it'}`);
        },
        () => this.write(s, command?.startsWith('git push') ? '● Pushed. Done.' : '● Done.'),
        () => this.setState(s, 'idle'),
        ...(then ? [then] : []),
      ];
    } else {
      s.queue = [
        () => {
          this.write(s, command?.startsWith('git push') ? '● Understood, I will not push.' : '● Understood.');
          this.setState(s, 'idle');
        },
      ];
    }
    this.setState(s, 'running', actor);
  }

  interruptTurn(s: Session, actor: Actor) {
    if (s.state === 'idle') return;
    this.endPrompt(s, 'Withdrawn', null);
    s.queue = [];
    this.write(s, '● Interrupted · What should Claude do instead?');
    this.setState(s, 'idle', actor);
  }

  pressKey(s: Session, key: string, actor: Actor) {
    this.record({ s, kind: 'key', value: key, actor: actor.name });
    if (key === 'esc' || key === 'ctrl-c') this.interruptTurn(s, actor);
    else if (key === 'enter') {
      if (s.buffer) this.submit(s, actor);
    } else if (s.prompt?.options.some((o) => o.key === key)) this.answer(s, key, actor);
  }

  /** Worktrees that hold work, by agent: agent.retire is refused (gate dirty) until the call answers for them. */
  readonly held = new Map<string, { path: string; files_changed: number; commits_ahead: number }[]>();

  /** agent.retire: held while a turn runs; refused while a worktree holds work and no answer came with the call; otherwise an idle open
   * session is closed and the agent and its seats are gone. */
  retire(s: Session, actor: Actor, worktree?: string) {
    const name = s.fx.name;
    if (s.open && s.state === 'running')
      return this.proposals.hold({
        title: `retire ${name}`,
        agent: name,
        waiting: [name],
        apply: () => this.retireNow(s, actor, worktree),
      });
    return this.retireNow(s, actor, worktree);
  }

  private retireNow(s: Session, actor: Actor, worktree?: string) {
    const name = s.fx.name;
    if (worktree !== undefined && worktree !== 'save' && worktree !== 'force')
      throw invalidParams(`worktree is save or force, not ${worktree}`, 'worktree');
    const held = this.held.get(name);
    if (held && !worktree)
      throw refused({ gate: 'dirty', reason: `${name} has work in its worktree.`, hint: undefined, data: { worktrees: held } });
    // Its seats (temps lent from it) go with it.
    const seats = [...this.sessions].filter(([, t]) => t.fx.view?.hired_from === name).map(([k]) => k);
    for (const key of [name, ...seats]) {
      this.sessions.delete(key);
      this.host.emit('agents', 'agent.removed', { agent: key, actor, data: { key } });
    }
    return this.accepted(`${name} is retired.`);
  }

  accepted(said: string, extra: Record<string, unknown> = {}) {
    return { accepted: true, said, ...extra };
  }

  /** The daemon's own typing: refused while a person holds the terminal, marked in the stream otherwise. */
  daemonTypes(s: Session, text: string): void {
    if (s.holder.kind !== 'daemon') throw refused({ gate: 'input_holder', reason: `${s.holder.name} holds the input` });
    this.record({ s, kind: 'text', value: text, actor: 'daemon' });
    this.edit(s, () => {
      s.lines.push(`> ${text}`);
    });
    this.pushTerminal(s, 'marker', (seq): Notifications['marker'] => ({
      terminal: tid(s),
      seq,
      at: this.host.iso(),
      kind: 'daemon_typed',
      actor: { kind: 'daemon', name: 'daemon' },
      text,
      format: 'text',
    }));
  }

  /** The gates every typing method passes: a session to type at, and nobody else holding the input. */
  gate(s: Session, c: Who) {
    if (!s.open) throw refused({ gate: 'state', reason: 'the agent has no open session' });
    if (s.holder.kind !== 'daemon' && s.holder.name !== c.caller.name)
      throw refused({ gate: 'input_holder', reason: `${s.holder.name} holds the input` });
  }

  /** Opens a session; the new screen follows the old text, as a terminal's scrollback would. */
  startSession(s: Session, actor: Actor, { wake }: { wake: boolean }) {
    if (s.open) throw refused({ gate: 'state', reason: 'the session is already open' });
    if (wake && !s.sessionId) throw refused({ gate: 'state', reason: 'there is no closed session to resume' });
    s.node = this.host.startNode(s);
    s.open = true;
    s.unprompted = !s.sessionId;
    s.hasTerminal = !s.structured;
    s.sessionId ??= `s-${s.fx.name}-${++s.counter}`;
    // A seeded status (off, stopped) was the closed session's: the new one's comes from its state.
    if (s.fx.view?.status) {
      const { status: _seeded, ...view } = s.fx.view;
      s.fx.view = view;
    }
    this.edit(s, () => {
      s.lines.push(...BANNER.map((l) => l.replace('{worktree}', s.fx.worktree)));
    });
    this.setState(s, 'starting', actor); // the launch, then its session ready at once
    this.setState(s, 'idle', actor);
    return this.accepted('Session started.');
  }

  restartSession(s: Session, actor: Actor, { fresh }: { fresh: boolean }) {
    if (s.stop?.refuse) throw refused({ gate: 'state', reason: s.stop.refuse });
    return this.endStop(s, () => {
      if (s.open) this.stopSession(s, 'close', actor);
      if (fresh) s.sessionId = null;
      return this.startSession(s, actor, { wake: false });
    });
  }

  /** Runs what ends an agent's stop, then tells Requests that its stopped row went. */
  endStop<T>(s: Session, run: () => T): T {
    const wasStopped = s.stop !== undefined;
    delete s.stop;
    const result = run();
    if (wasStopped) this.host.emit('for_you', 'for_you.changed', { data: {} });
    return result;
  }

  stopSession(s: Session, mode: unknown, actor: Actor) {
    if (mode !== 'exit' && mode !== 'close' && mode !== 'kill') throw badRequest('mode must be exit, close or kill', 'mode');
    if (!s.open) throw refused({ gate: 'state', reason: 'the agent has no open session' });
    this.endPrompt(s, 'Withdrawn', null);
    s.queue = [];
    s.open = false;
    if (mode === 'kill') s.hasTerminal = false;
    else this.write(s, '(session ended)');
    this.setState(s, mode === 'kill' ? 'no_terminal' : 'parked', actor);
    return this.accepted('Session ended.');
  }
}
