// The fake daemon's workroom: agent.create, a long-running operation that registers an agent, makes its worktree and starts it,
// reported on the operations topic.
import type { AgentOptions, LastAction, Operation, Repo, Timestamp } from '@handline/contract';
import { AGENTS, type AgentFixture } from '#src/fixtures.ts';
import { Failure, invalidParams, refused } from '#src/errors.ts';
import { assignLooks } from '#src/looks.ts';
import { identOf, segment } from '#src/names.ts';
import { newSession, view, type Session, type TaskCounter } from '#src/session.ts';
import { EFFORTS } from '#src/settings-defaults.ts';
import { moveModels, TOOL_MODELS, toolsOf } from '#src/toolmodels.ts';
import type { FakeAdmin } from '#src/admin.ts';

/** What the workroom needs of the daemon that hosts it: its topics, its agents and the repos and worktrees of its admin surface. */
interface Host {
  emit(topic: 'operations' | 'agents', type: string, f: { agent?: string; title?: string; data: Record<string, unknown> }): void;
  sessions: Map<string, Session>;
  tasks: TaskCounter;
  admin: Pick<FakeAdmin, 'worktrees' | 'effortDefaults'>;
  accounts: { list(): { accounts: { name: string; login_state: string; vendor?: string }[] } };
  spaces: {
    place(name: string, workspace: unknown, folder: unknown): { name: string; repo: Repo; git: boolean };
    defaultName(workspace: unknown): string;
    list(): { key: string }[];
    settle(agent: string, folder: string): void;
  };
  offices: { joined(workspace: string): void };
}
type Accepted = (said: string, extra?: object) => unknown;
type Launch = { kind: Operation['kind']; fx: AgentFixture; base: string; repo: Repo; fails?: string; retry?: Session };

const MODELS = ['fable', 'mythos', 'opus', 'sonnet', 'haiku'];
const ROLE_NOTES: Record<string, string> = {
  implementer: 'Builds a change on a branch and opens the pull request.',
  architect: 'Plans and reviews the design; does not build.',
  auditor: 'Reviews a branch before it goes up.',
};
/** A new agent's role when none is typed, as the daemon's. */
const DEFAULT_ROLE = 'Helps with anything in this workspace.';
const STEPS = ['registering the agent', 'making its worktree', 'starting the agent'];
const METHODS = /^(agent\.create|agent\.options|operation\.get)$/;

/** The made agent as the daemon's result names it: workspace/name, never by its key. */
const madeName = (key: string) => `${segment(key)}/${identOf(key).name}`;

export class FakeWork {
  /** A fixture can refuse a start after its lead and worktree have been registered. */
  readonly failStart = new Map<string, string>();
  /** How long each step of agent.create takes; a test that wants to see a step sets it. */
  stepMs = 0;
  /** Makes each step of agent.create wait until the test calls the returned function: one call lets one step finish. */
  stepByStep(): () => void {
    this.gates = [];
    return () => this.gates?.shift()?.();
  }
  private gates: (() => void)[] | null = null;
  private ops = new Map<string, Operation>();
  private count = 0;

  private host: Host;
  private now: () => Timestamp;

  constructor(host: Host, now: () => Timestamp) {
    this.host = host;
    this.now = now;
  }

  owns = (name: string): boolean => METHODS.test(name);
  lists = (): boolean => true;

  call(method: string, p: Record<string, unknown>, accepted: Accepted): unknown {
    switch (method) {
      case 'operation.get':
        return this.operation(p.operation);
      case 'agent.options':
        return this.options(p.agent);
      default:
        return this.create(p, accepted);
    }
  }

  /** agent.options: what the new-agent form offers, from the fake's repos, agents and accounts, and each workspace's default name; each
   * tool's models, and with an agent the tools it may move to. */
  private options(agent: unknown): AgentOptions {
    const { sessions, admin } = this.host;
    const s = typeof agent === 'string' ? sessions.get(agent) : undefined;
    const accounts = this.host.accounts.list().accounts;
    return {
      tool_models: TOOL_MODELS.map((m) => ({ ...m })),
      ...(s ? this.moves(s, accounts) : {}),
      repos: admin.worktrees.repos.map((r) => ({ ...r })),
      roles: [...new Set([...sessions.values()].map((s) => s.fx.role))].map((r) => ({ name: r, description: ROLE_NOTES[r] ?? r })),
      models: MODELS,
      model_versions: { fable: '5.2', opus: '5.5', sonnet: '5.5', haiku: '5.5' },
      efforts: [...EFFORTS],
      accounts: accounts.map((a) => ({ name: a.name, login_state: a.login_state })),
      default_names: Object.fromEntries(this.host.spaces.list().map((w) => [w.key, this.host.spaces.defaultName(w.key)])),
    };
  }

  /** An agent's tools it may move to, and the model a move to each other one starts on. */
  private moves(s: Session, accounts: { vendor?: string; login_state: string }[]): Pick<AgentOptions, 'tools' | 'move_models'> {
    const own = s.settings.vendor ?? 'claude';
    const tools = toolsOf(accounts, own);
    return {
      tools,
      move_models: moveModels({ own, model: s.settings.model, effort: s.settings.effort }, tools, this.host.admin.effortDefaults()),
    };
  }

  private operation(id: unknown): Operation {
    if (typeof id !== 'string') throw invalidParams('operation is a string', 'operation');
    const op = this.ops.get(id);
    if (!op) throw notFound(`no operation ${id}`, 'operation');
    return { ...op };
  }

  /** Whether operation id is still running: the fake has no first turn of its own, so a carry's loading lasts as long as the lead's start. */
  running = (id: string): boolean => this.ops.get(id)?.state === 'running';

  workspaceStartFailed(agent: string): boolean {
    const last = [...this.ops.values()].reverse().find((op) => op.kind === 'workspace.create' && op.agent === agent);
    return last?.state === 'failed' && last.result?.registered === true;
  }

  private create(p: Record<string, unknown>, accepted: Accepted) {
    const { base } = p;
    const blank = (v: unknown) => v === undefined || (typeof v === 'string' && !v.trim());
    if (p.workspace === undefined) throw invalidParams('workspace is the one the agent is made in', 'workspace');
    const typed = blank(p.name) ? this.host.spaces.defaultName(p.workspace) : p.name;
    if (typeof typed !== 'string' || !/^[^./\s]+$/.test(typed))
      throw invalidParams('name is a plain name in its workspace: no dot, no / and no spaces', 'name');
    const role = blank(p.role) ? DEFAULT_ROLE : p.role;
    if (typeof role !== 'string') throw invalidParams('role is the agent’s role, a string', 'role');
    for (const k of ['model', 'base'] as const)
      if (p[k] !== undefined && typeof p[k] !== 'string') throw invalidParams(`${k} is a string`, k);
    if (p.effort !== undefined && !EFFORTS.includes(String(p.effort)))
      throw invalidParams(`effort is one of ${EFFORTS.join(', ')}`, 'effort');
    if (p.account !== undefined) throw invalidParams('a new agent’s account is chosen when it starts; none can be named yet', 'account');
    const placed = this.host.spaces.place(typed, p.workspace, p.folder);
    const { name, repo: found } = placed;
    if (this.host.sessions.has(name)) throw refused({ gate: 'state', reason: `${name} is already an agent` });
    const fx: AgentFixture = {
      ...AGENTS[0],
      name,
      role,
      state: 'parked',
      account: null,
      task: null,
      // a plain folder is no repo: the agent works in the folder itself, on no branch
      worktree: placed.git ? `${found.path}.${name}` : found.path,
      branch: placed.git ? `agent/${name}` : '',
      session: null,
    };
    this.host.spaces.settle(name, found.path);
    const id = this.launch({ kind: 'agent.create', fx, base: typeof base === 'string' ? base : found.default_branch, repo: found });
    return accepted(`Creating ${name}.`, { operation: id });
  }

  /** Starts the operation that registers the agent, makes its worktree and starts it. A failed retry keeps the registered lead. */
  launch(input: Launch): string {
    const { kind, fx } = input;
    const id = `op-${++this.count}`;
    const op: Operation = {
      id,
      kind,
      state: 'running',
      step: null,
      steps_done: 0,
      steps_total: STEPS.length,
      message: null,
      result: null,
      agent: fx.name,
    };
    this.ops.set(id, op);
    setImmediate(() => void this.run({ ...input, op }));
    return id;
  }

  private async run({ op, fx, base, repo, fails, retry }: Launch & { op: Operation }): Promise<void> {
    const report = (o: Partial<Operation>) => {
      Object.assign(op, o);
      this.host.emit('operations', 'operation.progress', { agent: fx.name, title: `Creating <@${fx.name}>`, data: { ...op } });
    };
    report({ step: STEPS[0] });
    await this.wait();
    if (fails) return report({ state: 'failed', message: fails, result: { agent: madeName(fx.name), registered: retry !== undefined } });
    const s = retry ?? newSession(fx, this.now());
    if (!retry) {
      this.host.sessions.set(fx.name, s);
      assignLooks(this.host.sessions);
      this.host.emit('agents', 'agent.changed', { agent: fx.name, data: view(s, this.host.tasks) });
      this.host.offices.joined(identOf(fx.name).workspace);
    }
    report({ steps_done: 1, step: STEPS[1] });
    await this.wait();
    if (base !== repo.default_branch)
      return report({
        state: 'failed',
        message: `no branch ${base} in ${repo.name}`,
        result: { agent: madeName(fx.name), registered: true },
      });
    if (fx.branch && (!retry || !this.host.admin.worktrees.rows.some((row) => row.path === fx.worktree))) this.addRow(fx, repo);
    report({ steps_done: 2, step: STEPS[2] });
    await this.wait();
    const failure = this.failStart.get(fx.name);
    if (failure) {
      // the agent stays registered, and its row says why its start failed once the window that began it is closed
      s.fx.lastAction = this.started(failure, 'failed');
      this.host.emit('agents', 'agent.changed', { agent: fx.name, data: view(s, this.host.tasks) });
      return report({ state: 'failed', message: failure, result: { agent: madeName(fx.name), registered: true } });
    }
    const up = newSession({ ...s.fx, state: 'idle', session: `s-${fx.name}`, lastAction: this.started('Started.', 'done') }, this.now());
    up.settings = retry ? s.settings : { ...up.settings, look: s.settings.look };
    this.host.sessions.set(fx.name, up);
    this.host.emit('agents', 'agent.changed', { agent: fx.name, data: view(up, this.host.tasks) });
    report({ state: 'done', steps_done: 3, step: null, message: null, result: { agent: madeName(fx.name), registered: true } });
  }

  private actions = 0;

  /** The agent_start action of an agent that ended `state`: agents.list's last_action. */
  private started(said: string, state: 'done' | 'failed'): LastAction {
    const at = Math.floor(Date.parse(this.now()) / 1000);
    return { id: ++this.actions, kind: 'agent_start', state, stage: 'start', said, started_at: at, ended_at: at };
  }

  /** The worktree the operation made: a row of worktrees.list. */
  private addRow(fx: AgentFixture, repo: Repo): void {
    this.host.admin.worktrees.rows.push({
      path: fx.worktree,
      repo: repo.name,
      branch: fx.branch,
      owner: fx.name,
      parent: null,
      children: [],
      status: 'todo',
      changed: [],
      base: 'main',
      files_changed: 0,
      commits_ahead: 0,
      size_bytes: null,
      pr: null,
    });
  }

  private wait = (): Promise<void> => new Promise((done) => (this.gates ? this.gates.push(done) : setTimeout(done, this.stepMs)));
}

const notFound = (message: string, what: string) => new Failure('not_found', message, { what });
