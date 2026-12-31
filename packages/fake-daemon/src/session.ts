import { deviceStatus } from '#src/session-device-status.ts';
import type { TaskCounter } from '#src/session-device-status.ts';
export type { TaskCounter } from '#src/session-device-status.ts';
import { PROTOCOL } from '@handline/contract';
import type {
  AgentDetail,
  AgentView,
  DaemonStatus,
  InputHolder,
  MacAsk,
  MachineNeed,
  Methods,
  Notifications,
  Prompt,
  Row,
  TerminalRun,
  Timestamp,
} from '@handline/contract';
import { BANNER, type AgentFixture } from '#src/fixtures.ts';
import type { FakeAccounts } from '#src/accounts.ts';
import type { FakeAdmin } from '#src/admin.ts';
import type { FakeInbox } from '#src/inbox.ts';
import { identOf } from '#src/names.ts';
import { Failure, badRequest, refused } from '#src/errors.ts';
import { lookOf } from '#src/looks.ts';
import { defaultSettings, settingsOf } from '#src/settings.ts';
import { regDefault } from '#src/settingsreg.ts';
import { effortFor, type EffortDefaults } from '#src/toolmodels.ts';
import type { FakeRules } from '#src/workspacerules.ts';

export const ROWS = 24,
  COLS = 80;
/** A card's title by its kind, as the daemon gives one from a hook or the session file. */
const NEEDS_TITLE = { permission: 'Waiting for your OK', question: 'Asked you a question', dialog: 'Waiting at a dialog' } as const;
export const DAEMON_HOLDER: InputHolder = { kind: 'daemon', name: 'daemon', since: null };
export const row = (text: string): Row => ({ text });

/** A frame as a styled watcher gets it: the same rows with their colour, marked with the attach's format. */
export function styledFrame(n: Notifications['frame'], cols: number): Notifications['frame'] {
  return {
    ...n,
    format: 'styled',
    lines: n.lines?.map((r) => styledRow(r.text, cols)),
    changed: n.changed?.map((c) => ({ ...c, row: styledRow(c.row.text, cols) })),
  };
}

/** A row with colour, the way `coded` does it for bytes: the prompt marker cyan, the agent's bullet green. */
export function styledRow(text: string, cols = Infinity): Row {
  text = [...text].slice(0, cols).join('');
  if (text.startsWith('> ')) return { text, spans: [{ from: 0, to: 1, style: { fg: 6 } }] };
  if (text.startsWith('●')) return { text, spans: [{ from: 0, to: 1, style: { fg: 2, bold: true } }] };
  return { text };
}

export interface Session {
  fx: AgentFixture;
  state: string;
  since: Timestamp;
  sessionId: string | null;
  open: boolean;
  node?: string; // the machine its last session opened on
  unprompted?: boolean; // opened as an empty conversation (not a resume) and no prompt since
  hasTerminal: boolean;
  lines: string[];
  seq: number;
  cols: number;
  rows: number;
  buffer: string; // typed, Enter not yet pressed
  composing: boolean; // the last line shows the buffer
  holder: InputHolder;
  unheld?: [number, number]; // the size before the viewers' first resize while nobody held the input
  prompt: Prompt | null;
  /** Its newest row of macOS permission windows with one still up (AgentDetail.macos_ask). */
  macosAsk?: MacAsk;
  /** How each prompt that closed ended, by its id: what prompt.answer's settled refusal carries. */
  ended?: Record<string, { answer_label: string; answer_by: string | null }>;
  structured?: boolean; // played as a structured session by the transcript
  queue: (() => void)[]; // the scripted turn, one step per tick
  counter: number;
  settings: Record<string, string>; // its own fields, as text
  strip?: Partial<Methods['agent.strip']['result']>; // what a test sets over the numbers agent.strip answers
  handle?: string; // a shell shell.open started: its terminal handle, with no agent session behind it
  received: { kind: 'text' | 'key'; value: string; actor: string }[]; // what reached the terminal
  // agent.jobs's, a test sets them; none by default. command, stoppable and server are what a shell has unless a test says.
  jobs?: (Omit<Methods['agent.jobs']['result']['jobs'][number], 'command' | 'stoppable' | 'server'> &
    Partial<Pick<Methods['agent.jobs']['result']['jobs'][number], 'command' | 'stoppable' | 'server'>>)[];
  renamed?: string; // the name agent.rename gave it; its key stays
  /** The daemon has stopped trying to run it (a Restart ends it): the kind, when it began, and the reason a Restart is refused with, if one is. */
  stop?: { kind: 'stuck' | 'start' | 'wake' | 'handoff'; since: Timestamp; refuse?: string };
  run?: TerminalRun; // the command run this window was opened for; none for a plain shell or an agent's terminal
}

/** How one connection watches a terminal: the format it asked for, and its own notice counter when that is bytes. */
export interface Attach {
  format: 'text' | 'bytes' | 'styled';
  seq: number;
}

/** An agent's terminal handle: opaque, as a tmux pane id, so no text a client reads carries the agent's key; the same for a key in every run. */
export const tid = (s: Session) => s.handle ?? `%${fnv1a(s.fx.name).toString(16)}`;

function fnv1a(text: string): number {
  let hash = 0x811c9dc5;
  for (let i = 0; i < text.length; i++) hash = Math.imul(hash ^ text.charCodeAt(i), 0x01000193) >>> 0;
  return hash;
}

/** The session whose terminal is `id`; not_found when none is. */
export function byTerminal(sessions: Map<string, Session>, id: unknown, method?: 'terminal.attach'): Session {
  const s = [...sessions.values()].find((x) => tid(x) === id);
  if (s) return s;
  if (method === 'terminal.attach' && typeof id === 'string') {
    // Match the live host lookup. The fake has a local terminal list and no runner terminal hosts.
    const separator = id.indexOf(':');
    if (separator > 0 && separator < id.length - 1 && !id.startsWith('%'))
      throw refused({ gate: 'state', reason: 'the terminal host could not be reached' });
    throw new Failure('not_found', `no terminal ${id}`, { what: 'terminal', name: id });
  }
  throw new Failure('not_found', `no terminal ${String(id)}`);
}

export function newSession(fx: AgentFixture, since: Timestamp): Session {
  const open = fx.session !== null;
  return {
    fx,
    state: fx.state,
    since,
    sessionId: fx.session,
    open,
    hasTerminal: fx.state !== 'no_terminal',
    lines: open ? BANNER.map((l) => l.replace('{worktree}', fx.worktree)) : [],
    seq: 0,
    cols: COLS,
    rows: ROWS,
    buffer: '',
    composing: false,
    holder: DAEMON_HOLDER,
    prompt: null,
    queue: [],
    counter: 0,
    settings: { ...defaultSettings(fx.model, fx.effort), ...(fx.vendor && { vendor: fx.vendor }) },
    received: [],
  };
}

/** The screen as `rows` lines, padded with blanks. */
export function visible(s: Session): string[] {
  const tail = s.lines.slice(-s.rows);
  return [...tail, ...Array(s.rows - tail.length).fill('')];
}
export const scrolledOff = (s: Session): number => Math.max(0, s.lines.length - s.rows);

/** The agent's view, with task_count as the daemon counts it unless the fixture pins one. */
export function view(s: Session, tasks: TaskCounter, defaults?: EffortDefaults): AgentView {
  return {
    ...identOf(s.fx.name, s.fx.view?.hired_from),
    ...(s.renamed && { name: s.renamed }),
    role: s.fx.role,
    model: s.fx.model,
    effort: effortFor(s.settings.model, s.settings.effort, defaults),
    state: s.state,
    state_since: s.since,
    state_detail: '',
    wall_reason: s.fx.wall ? 'usage limit' : null,
    ...(s.fx.wall && { status: { state: 'stopped', reason: 'wall', text: 'Usage limit', until: null, since: s.since, tasks: [] } }),
    account: s.fx.account,
    task: s.fx.task,
    cache_until: s.open && s.state === 'idle' ? new Date(Date.parse(s.since) + 5 * 60_000).toISOString() : null,
    has_dialog: s.prompt !== null,
    needs_you: s.prompt
      ? {
          kind: s.prompt.kind === 'permission' || s.prompt.kind === 'question' ? s.prompt.kind : 'dialog',
          since: s.prompt.since,
          title: NEEDS_TITLE[s.prompt.kind === 'permission' || s.prompt.kind === 'question' ? s.prompt.kind : 'dialog'],
          text: s.prompt.reason ?? s.prompt.command ?? null,
          source: 'hook',
        }
      : null,
    background: [],
    servers: [],
    ...(s.structured && { structured: true }),
    task_count: tasks.taskCount(s.fx.name, s.fx.task?.id ?? null),
    waits_on: s.state === 'running' ? null : tasks.waitsOn(s.fx.name, s.fx.task?.id ?? null),
    steps: tasks.steps(s.fx.task?.id ?? null),
    held_on: null,
    seat_wait: null,
    needs_login: null,
    ...(lookOf(s) !== null && { look: lookOf(s)! }),
    session_mode_now: !s.open ? null : s.structured ? 'chat' : 'terminal',
    ...(s.fx.lastAction && { last_action: s.fx.lastAction }),
    ...tasks.deviceMoveRow?.(s.fx.name, s.fx.task?.id),
    ...s.fx.view,
    ...deviceStatus(s, tasks),
  };
}

/** An agent's open prompts: its session's, and those a seed put in the inbox. */
export const promptsOf = (s: Session, inbox: FakeInbox): Prompt[] => [
  ...(s.prompt ? [s.prompt] : []),
  ...inbox.prompts.filter((p) => p.agent === s.fx.name),
];

/** agent.get; its mode and effort are the ones a session starts with, and its session_mode in force is its own, else its workspace's (wsMode). */
export function detail(
  s: Session,
  {
    sessions,
    tasks,
    rules,
    inbox,
    accounts,
    admin,
  }: { sessions: Map<string, Session>; tasks: TaskCounter; rules: FakeRules; inbox: FakeInbox; accounts: FakeAccounts; admin: FakeAdmin },
  wsMode: 'terminal' | 'chat' = 'terminal',
): AgentDetail {
  const settings = settingsOf(sessions, s);
  const defaults = admin.effortDefaults();
  const row = view(s, tasks, defaults);
  return {
    ...row,
    worktree: { path: s.fx.worktree, branch: s.fx.branch, repo: s.fx.repo ?? null },
    cwd: s.fx.worktree,
    terminal: s.hasTerminal ? tid(s) : null,
    session_id: s.sessionId,
    session_open: s.open,
    ...(s.open && s.unprompted && { session_unprompted: true }),
    input_holders: s.structured ? [] : [s.holder],
    account_pick: { account: s.fx.account, reason: 'fixture' },
    account_label: s.fx.account ? (accounts.list().accounts.find((a) => a.name === s.fx.account)?.label ?? s.fx.account) : null,
    prompt: promptsOf(s, inbox)[0] ?? null,
    macos_ask: s.macosAsk ?? null,
    settings: {
      ...settings,
      mode: rules.capMode(row.workspace, settings.mode || String(regDefault('mode'))),
      effort: effortFor(settings.model, settings.effort, defaults),
      session_mode_in_force: settings.session_mode || wsMode,
    } as AgentDetail['settings'],
    mcp_servers: [
      { name: 'pencil', transport: 'stdio', target: 'pencil-mcp' },
      { name: 'vercel', transport: 'http', target: 'https://mcp.vercel.com' },
    ],
    project_rules: [{ name: 'AGENTS.md', path: `${s.fx.worktree}/AGENTS.md`, lines: 218 }],
  };
}

/** accounts.list for a daemon given account names (each with the agents whose fixture names it); refused as unsupported without them. */
export function accountsReply(names: string[] | null, sessions: Session[]) {
  if (!names) throw refused({ gate: 'unsupported', reason: 'the fake daemon does not serve accounts.list' });
  const accounts = names.map((name) => ({
    name,
    label: name,
    vendor: 'claude',
    login_state: 'ok' as const,
    five_hour: null,
    weekly: null,
    agents: sessions.filter((s) => s.fx.account === name).map((s) => s.fx.name),
    moves: [],
    recover: false,
  }));
  return { accounts };
}

export function statusReply({
  sessions,
  unread,
  startedAt,
  needs = [],
  keepAwake = 'off',
  paused = null,
  startsHeld = null,
  missing = [],
  vendors = [],
  githubRemote = false,
  health = null,
  weeks,
  relayPages,
  diskFree,
}: {
  sessions: Map<string, Session>;
  unread: number;
  startedAt: Timestamp;
  needs?: readonly MachineNeed[];
  keepAwake?: string;
  paused?: object | null;
  startsHeld?: 'hold' | null;
  missing?: readonly { tool: string; fix: string }[];
  vendors?: readonly { vendor: string; binary: string; installed: boolean; fix: string }[];
  githubRemote?: boolean;
  health?: object | null;
  weeks: NonNullable<DaemonStatus['weeks']>;
  relayPages: boolean;
  diskFree?: number;
}) {
  const by_state: Record<string, number> = {};
  for (const s of sessions.values()) by_state[s.state] = (by_state[s.state] ?? 0) + 1;
  // the sleep lock is held under on, and under working while an agent runs; the fake has held it since it started
  const held = keepAwake === 'on' || (keepAwake === 'working' && (by_state.running ?? 0) > 0);
  return {
    alive: true,
    version: 'fake0000',
    protocol: PROTOCOL,
    schema: 1,
    started_at: startedAt,
    terminal_host: { name: 'fake', health: 'ok' },
    agents: { total: sessions.size, by_state },
    inbox: { unread },
    resources: fakeResources(sessions, startedAt, diskFree),
    keep_awake: { mode: keepAwake, held, ...(held ? { since: startedAt } : {}) },
    weeks,
    relay_pages: relayPages,
    ...(needs.length ? { needs_you: [...needs] } : {}),
    ...(paused ? { paused } : {}),
    starts_held: startsHeld,
    ...(health ? { health } : {}),
    ...(missing.length ? { missing_tools: [...missing] } : {}),
    ...(githubRemote ? { github_remote: true } : {}),
    ...(vendors.length ? { vendors: vendors.map((v) => ({ ...v })) } : {}),
  };
}

const GB = 2 ** 30;

const MB = 2 ** 20;
type Work = { command: string; cpu: number; rss: number; running?: boolean };
/** What agents have going beside their claude: in every nine the first three, each one of these. The one that ended is heavier than what runs. */
const WORK: Work[][] = [
  [
    { command: 'go build ./...', cpu: 320, rss: 700 * MB, running: false },
    { command: 'go test ./internal/daemon -run TestLoad', cpu: 90, rss: 900 * MB },
    { command: '/opt/homebrew/go/pkg/tool/darwin_arm64/compile -o /tmp/go-build45/b549/_pkg_.a', cpu: 40, rss: 520 * MB },
  ],
  [{ command: 'node /work/app/node_modules/.bin/vite build', cpu: 70, rss: 800 * MB }],
  [{ command: '/usr/bin/git rebase origin/main', cpu: 12, rss: 40 * MB }],
];

/** The agents that run on the master's own machine: those with a session up in these workspaces. The others' run elsewhere. */
const HERE = ['handline', 'crew', 'site', 'shop'];
export const upOf = (sessions: Map<string, Session>) =>
  [...sessions].filter(([name, s]) => HERE.includes(name.split('.')[0] ?? '') && (s.state === 'running' || s.state === 'idle'));

/** Each agent's processes at fixed figures. */
function workOf(sessions: Map<string, Session>): [string, Work[]][] {
  return upOf(sessions).map(([name, s], i) => {
    const on = s.state === 'running';
    const claude = { command: '/usr/local/bin/claude --print --verbose', cpu: on ? 8 : 0.5, rss: (280 + (i % 5) * 40) * MB };
    return [name, [claude, ...(WORK[i % 9] ?? [])]];
  });
}

const sumOf = (work: Work[], of: 'cpu' | 'rss') => work.reduce((n, w) => n + (w.running === false ? 0 : w[of]), 0);

/** The daemon's measure of what each agent and the machine use, the same figures as load.get's. */
function fakeResources(sessions: Map<string, Session>, at: Timestamp, diskFree = 120 * GB) {
  const agents: Record<string, { cpu_pct: number; rss_bytes: number }> = {};
  for (const [name, work] of workOf(sessions)) agents[name] = { cpu_pct: sumOf(work, 'cpu'), rss_bytes: sumOf(work, 'rss') };
  return { at, agents, machine: { disk_free_bytes: diskFree, disk_total_bytes: 500 * GB } };
}

type LoadParams = { minutes?: unknown; agent?: unknown };

/** load.get with fixed figures: each agent's processes, one that ended among them, Handline's own, and one that is nobody's. */
export function loadReply(sessions: Map<string, Session>, at: Timestamp, p: LoadParams) {
  if (
    p.minutes !== undefined &&
    p.minutes !== null &&
    (!Number.isInteger(p.minutes) || (p.minutes as number) < 0 || (p.minutes as number) > 10080)
  )
    throw badRequest('minutes is a whole number from 0 to 10080', 'minutes');
  if (p.agent !== undefined && p.agent !== null && typeof p.agent !== 'string') throw badRequest('agent is a string', 'agent');
  const proc = ({ pid, agent, command, cpu, rss, running = true }: Work & { pid: number; agent: string | null }) => ({
    pid,
    ppid: agent ? 1 : 0,
    agent,
    found_by: agent ? ('env' as const) : null,
    command,
    started: at,
    cpu_pct: cpu,
    rss_bytes: rss,
    running,
    sampled: at,
  });
  const agents = [];
  const processes = [];
  let pid = 1000;
  // A temp's processes count in the row of the agent it stands for.
  const under = new Map<string, Work[]>();
  for (const [name, work] of workOf(sessions)) {
    const agent = sessions.get(name)?.fx.view?.hired_from ?? name;
    under.set(agent, [...(under.get(agent) ?? []), ...work]);
  }
  for (const [name, work] of under) {
    if (typeof p.agent === 'string' && p.agent !== name) continue;
    const rows = work.map((w) => proc({ ...w, pid: pid++, agent: name })).sort((a, b) => b.cpu_pct - a.cpu_pct);
    const running = rows.filter((r) => r.running).length;
    processes.push(...rows);
    agents.push({
      agent: name,
      cpu_pct: sumOf(work, 'cpu'),
      rss_bytes: sumOf(work, 'rss'),
      processes: running,
      found_by_env: running,
      found_by_tree: 0,
      top: rows.slice(0, 3),
    });
  }
  const part = (rows: ReturnType<typeof proc>[]) => ({
    cpu_pct: rows.reduce((n, r) => n + r.cpu_pct, 0),
    rss_bytes: rows.reduce((n, r) => n + r.rss_bytes, 0),
    processes: rows.length,
    top: rows,
  });
  const handline = part([
    proc({ pid: 400, agent: null, command: 'handlined', cpu: 90, rss: 150 * 2 ** 20 }),
    proc({ pid: 401, agent: null, command: 'Handline Helper (Renderer)', cpu: 40, rss: 250 * 2 ** 20 }),
  ]);
  const other = part([proc({ pid: 500, agent: null, command: 'WindowServer', cpu: 12, rss: 300 * 2 ** 20 })]);
  const all = [...agents, handline, other];
  return {
    at,
    every_s: 5,
    machine: {
      cores: 10,
      load_1m: 3.2,
      load_per_core: 0.32,
      ram_total_bytes: 32 * GB,
      ram_used_bytes: 20 * GB,
      ram_free_bytes: 12 * GB,
      disk_free_bytes: 120 * GB,
      disk_total_bytes: 500 * GB,
    },
    total: {
      cpu_pct: all.reduce((n, a) => n + a.cpu_pct, 0),
      rss_bytes: all.reduce((n, a) => n + a.rss_bytes, 0),
      processes: all.reduce((n, a) => n + a.processes, 0),
    },
    agents: agents.sort((a, b) => b.cpu_pct - a.cpu_pct),
    handline,
    other,
    processes: [...processes, ...handline.top, ...other.top],
    sampling: { samples: 12, mean_ms: 8.5 },
    ...(typeof p.minutes === 'number' && p.minutes > 0 ? { series: {} } : {}),
  };
}
