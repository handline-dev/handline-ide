// The fake daemon's own methods: the handshake, who is calling, the subscription, the status and the agents, pairing, pull requests.
import { METHODS, PROTOCOL, ROLE_ORDER, type MethodName, type Person, type Role, type Timestamp, type Topic } from '@handline/contract';
import type { FakeRules } from '#src/workspacerules.ts';
import { unsharedOf } from '#src/unshared.ts';
import type { FakeAccounts } from '#src/accounts.ts';
import type { FakeAdmin } from '#src/admin.ts';
import { weeksOf } from '#src/usage.ts';
import { seatsOf } from '#src/usage-vendors.ts';
import { MASTER_NODE } from '#src/lentnode.ts';
import { TERMINAL_CAPS, TEXT_CAPS, viewerOf, type Conn } from '#src/conn.ts';
import { healthWith } from '#src/disklow.ts';
import { loginNeedFor } from '#src/loginneeds.ts';
import { badRequest, Failure, invalidParams, refused } from '#src/errors.ts';
import type { Script } from '#src/script.ts';
import type { Knobs } from '#src/knobs.ts';
import type { EventLog } from '#src/eventlog.ts';
import type { FakeInbox } from '#src/inbox.ts';
import type { FakePairing } from '#src/pairing.ts';
import type { FakePeople } from '#src/people.ts';
import { agentNode, type Places } from '#src/agentnode.ts';
import { runningList, runningStop } from '#src/running.ts';
import { assignLooks } from '#src/looks.ts';
import { joinPerson } from '#src/personjoin.ts';
import { endDeviceConnections, revokeDevice } from '#src/devicecalls.ts';
import { loadOf, newestOf } from '#src/deviceload.ts';
import { OWNER } from '#src/names.ts';
import { subscribeTopics } from '#src/resume.ts';
import { detail, loadReply, newSession, promptsOf, statusReply, view, type Session, type TaskCounter } from '#src/session.ts';

/** What these methods need of the daemon that hosts them. */
export interface CoreHost {
  readonly sessions: Map<string, Session>;
  readonly tasks: TaskCounter & Places['tasks'] & { waitsBetween(viewer: string, other: string): NonNullable<Person['waits']> };
  readonly inbox: FakeInbox;
  readonly admin: FakeAdmin;
  readonly knobs: Knobs;
  readonly script: Script;
  readonly accounts: FakeAccounts;
  readonly spaces: {
    folderFor(key: string): string | null;
    modeOf(key: string): 'terminal' | 'chat';
    machineOf(key: string): string;
    pinnedMachine(key: string): string | undefined;
    list(): { key: string }[];
  };
  readonly rules: FakeRules;
  readonly pairing: FakePairing;
  readonly conns: ReadonlySet<Conn>;
  readonly people: FakePeople;
  readonly log: EventLog;
  readonly unservedTopics: Set<Topic>;
  readonly serveBytes: boolean;
  readonly relayPages: boolean;
  /** hello's capabilities.master: this daemon is master, with this node id and number; null for none named. */
  readonly master: { node: string; number: number } | null;
  readonly deviceRole: Role;
  readonly now: () => Date;
  iso(): Timestamp;
  emit(topic: Topic, type: string, f: { title?: string; data?: Record<string, unknown> }): void;
  /** Everything that may leave a method out of what this daemon lists and serves. */
  readonly served: { lists(name: string): boolean }[];
}

export const mayCall = (role: Role, lowest: Role, asked?: string): boolean =>
  ROLE_ORDER.indexOf(role) >= ROLE_ORDER.indexOf(lowest) || (role === 'agent' && asked === 'agent.move');

export function hello(d: CoreHost, c: Conn, p: Record<string, unknown>): unknown {
  if (typeof p.client !== 'string') throw badRequest('hello needs client', 'client');
  if (typeof p.protocol !== 'number') throw badRequest('hello needs protocol', 'protocol');
  if (p.protocol < 1)
    throw refused({
      gate: 'protocol',
      reason: `protocol ${p.protocol} is below the daemon's min_client 1`,
      hint: 'Open the Handline app.',
    });
  const device = c.network ? d.pairing.hello(p.token) : undefined;
  if (device) {
    c.role = device.role ?? d.deviceRole;
    c.paired = true;
    if (device.phone) c.doorsTold ??= '';
    c.caller = { kind: 'device', key: device.person, device: device.id, name: device.name };
  } else if (d.pairing.here) c.caller = { ...c.caller, device: d.pairing.here };
  c.helloed = true;
  c.client = p.client;
  if (c.caller.name === 'unknown') c.caller = { ...c.caller, name: p.client };
  return {
    protocol: PROTOCOL,
    min_client: 1,
    daemon: 'fake0000',
    schema: 1,
    role: c.role,
    caller: c.caller,
    capabilities: {
      patches: true,
      ...(d.serveBytes ? TERMINAL_CAPS : TEXT_CAPS),
      // Its cluster's name, as the Go daemon's hello gives it (a runner, which the fake never is, gives none).
      ...(d.master ? { master: d.master } : {}),
      cluster: d.admin.cluster(d.iso()),
    },
    transport: c.network ? 'network' : 'local',
    methods: Object.entries(METHODS)
      .filter(([name]) => d.served.every((m) => m.lists(name)))
      .map(([name, m]) => ({ name, since: m.since, role: m.role, allowed: mayCall(c.role, m.role) })),
  };
}

function nodeStatus(d: CoreHost) {
  const at = d.iso();
  const up = [...d.sessions].filter(([, session]) => session.open && (session.state === 'running' || session.state === 'idle'));
  const agentsOn = (node: string) => {
    const here = up.filter(([, session]) => agentNode(session, d) === node);
    return {
      working: here.filter(([, session]) => session.state === 'running').length,
      total: here.length,
      keys: here.map(([key]) => key),
    };
  };
  const lentAgents = (node: Record<string, unknown>) => {
    const actual = agentsOn(String(node.id));
    const seeded = node.agents as { working: number; total: number; keys: string[] } | undefined;
    if (!node.online) return null;
    if (!seeded || seeded.keys.length) return actual;
    return { ...actual, working: actual.working + seeded.working, total: actual.total + seeded.total };
  };
  const own = { id: MASTER_NODE, person: OWNER, name: 'mac', joined_at: at, last_seen: at, master_number: 1 };
  const mine = {
    ...own,
    master: true,
    self: true,
    online: true,
    on: true,
    cli_installs: { claude: true, codex: true },
    blockers: [],
    workspaces: d.admin.workspacesOn(MASTER_NODE),
    device: 'd-master',
    cpu_limit_pct: d.admin.limits.cpuOf('d-master'),
    cellular_limit: d.admin.limits.cellularOf('d-master'),
    own_tasks: d.admin.limits.ownOf('d-master'),
    relayed: false,
    metered: null,
    cpu_hour_pct: 34,
    ...loadOf(0, { online: true }),
    agents: agentsOn(MASTER_NODE),
    battery: null,
    unshared_sessions: [],
    shared: d.admin.shares.mode(MASTER_NODE) !== 'off',
    version: d.admin.nodeUpdate.master,
  };
  const lent = d.admin.lentNodes(at);
  const newest = newestOf(lent, d.admin.nodeUpdate.master);
  const last = d.admin.nodeUpdate.actions.last(MASTER_NODE, 'update', 'make_main');
  const nodes = [
    { ...mine, update_to: newest || null, updating: d.admin.nodeUpdate.masterUpdating(), ...(last ? { last_action: last } : {}) },
    ...lent.map((n) => ({
      ...n,
      agents: lentAgents(n),
      shared: d.admin.shares.mode(String(n.id)) !== 'off',
      unshared_sessions: unsharedOf(d).on(String(n.id)),
    })),
  ];
  return {
    master: { id: own.id, number: 1 },
    nodes,
    cluster: d.admin.cluster(at),
    newest,
  };
}

function redeemDevice(d: CoreHost, p: Record<string, unknown>, connection: Conn): object {
  const { token, device, pairing, node, replaced, rotated } = d.pairing.redeem(p, connection.door, { at: d.iso() });
  if (replaced) {
    device.notices = (d.admin.device(replaced) as { notices?: typeof device.notices }).notices ?? device.notices;
    d.admin.revoke(replaced);
    d.emit('devices', 'device.revoked', { data: { device: replaced } });
    endDeviceConnections(d.conns, replaced, connection);
  }
  if (rotated) endDeviceConnections(d.conns, rotated, connection);
  const paired = d.admin.join(device);
  d.emit('devices', 'device.paired', { title: `${paired.name} paired`, data: { ...paired, pairing } });
  return {
    token,
    device: device.id,
    node,
    ...(node && device.person ? { login_owner: d.people.loginOwnerOf(device.person) } : {}),
  };
}

/** people.list for the caller: each other person's waits and every person's tools. */
function peopleOf(d: CoreHost, c: Conn) {
  return d.people.listFor(c.caller.key, c.role, {
    waits: (other) => d.tasks.waitsBetween(c.caller.key, other),
    tools: (person) => d.accounts.toolsOf(person),
  });
}

/** The fake master has no runner's link, so it answers a takeover's calls as a master answers an app; the rest it does not serve. */
function otherCall(method: string): never {
  // a master has no node.promote
  if (method === 'node.promote') throw Object.assign(badRequest('no such method: node.promote', 'method'), { rpc: -32601 });
  if (method === 'node.handover') throw refused({ gate: 'node', reason: "node.handover is a runner's own call, on its link" });
  if (method === 'node.took_over' || method === 'node.handover_failed')
    throw refused({ gate: 'node', reason: 'this main computer handed over to no machine on this link' });
  throw refused({ gate: 'unsupported', reason: `the fake daemon does not serve ${method}` });
}

/** The methods that belong to no area; refused as unsupported when it is none of them. */
export function coreCall({
  d,
  c,
  method,
  p,
  ok,
  agent,
}: {
  d: CoreHost;
  c: Conn;
  method: string;
  p: Record<string, unknown>;
  ok: (said: string, extra?: object) => object;
  agent: () => Session;
}): unknown {
  if (method.startsWith('signin.')) return d.pairing.signin.call(method, p, () => ok('Signed out.'));
  switch (method as MethodName) {
    case 'whoami':
      return {
        caller: c.caller,
        role: c.role,
        methods: Object.entries(METHODS).map(([name, m]) => ({ name, since: m.since, role: m.role, allowed: mayCall(c.role, m.role) })),
      };
    case 'daemon.status':
      return daemonStatus(d);
    case 'load.get':
      return loadReply(d.sessions, d.iso(), p);
    case 'running.list':
      return runningList(d.sessions, d.sessions.keys().next().value ?? null, d.iso());
    case 'running.stop':
      return runningStop(d.sessions, d.iso(), p.ids);
    case 'agents.list': {
      if (p.status !== undefined && typeof p.status !== 'boolean') throw invalidParams('status is true or false', 'status');
      assignLooks(d.sessions);
      const defaults = d.admin.effortDefaults();
      const person = viewerOf(c);
      return {
        agents: [...d.sessions.values()].map((s) => {
          const v = loginNeedFor(view(s, d.tasks, defaults), person);
          return { ...v, folder: d.spaces.folderFor(v.key), node: agentNode(s, d) };
        }),
      };
    }
    case 'people.list':
      return peopleOf(d, c);
    case 'presence.office': {
      const office = p.workspace;
      if (office !== null && (typeof office !== 'string' || !/^w\d+$/.test(office)))
        throw invalidParams('workspace is a workspace key, such as w1, or null', 'workspace');
      if (office !== null && !d.spaces.list().some((w) => w.key === office))
        throw new Failure('not_found', `no workspace ${office}`, { what: 'workspace' });
      if (c.caller.kind === 'agent') throw refused({ gate: 'role', reason: "only a person's app reports the office it has open" });
      if (d.people.shows(c, office)) d.emit('people', 'people.changed', {});
      return ok('office told');
    }
    case 'person.invite':
    case 'person.new_link':
    case 'person.rename':
    case 'person.set_look':
    case 'person.set_role':
    case 'person.remove':
    case 'person.leave': {
      const r = d.people.call(method, p, c.caller.key);
      if (method === 'person.remove' || method === 'person.leave') {
        const person = method === 'person.remove' ? String(p.person) : c.caller.key;
        d.pairing.forgetCodesOf(person);
        for (const device of d.admin.deviceIdsOf(person)) revokeDevice(d, c, device);
        d.accounts.removeOf(person);
      }
      d.emit('people', 'people.changed', {});
      return r;
    }
    case 'person.join':
      return joinPerson(d, c, p);
    case 'node.status':
      return nodeStatus(d);
    case 'agent.get': {
      const s = agent();
      const mode = d.spaces.modeOf(s.fx.name);
      return loginNeedFor(detail(s, d, mode), viewerOf(c));
    }
    case 'subscribe': {
      const topics = subscribeTopics(p, d.unservedTopics);
      if (topics.includes('device_asks') && !mayCall(c.role, 'member'))
        throw refused({ gate: 'role', reason: 'device_asks is for a member' });
      c.topics = new Set(topics);
      return { cursor: d.log.head };
    }
    case 'unsubscribe':
      for (const t of (p.topics as Topic[] | undefined) ?? []) c.topics?.delete(t);
      return {};
    case 'prompt.list': {
      return { prompts: promptsOf(agent(), d.inbox) };
    }
    case 'tools.install':
      return installTool(d, p);
    case 'device.pair':
      return d.pairing.pair({
        accepted: ok,
        host: p.host,
        chosen: d.admin.addresses().network_addresses ?? null,
        ttl: p.ttl_s,
        person: viewerOf(c) || OWNER,
        role: c.role === 'member' ? 'member' : undefined,
      });
    case 'device.redeem':
      return ok('Paired.', redeemDevice(d, p, c));
    case 'device.redeem_failed':
      return ok('Noted.', d.pairing.giveUp(p.code, p.reason));
    case 'app.state':
      return appState(d, c, p);
    case 'permission.ask':
    case 'task.begin':
      // Only an agent's own session asks or begins; the fake plays no session's side of either.
      if (c.caller.kind !== 'agent') throw refused({ gate: 'role', reason: "only an agent's own session may call " + method });
      throw refused({ gate: 'unsupported', reason: `the fake daemon does not serve ${method}` });
    default:
      return otherCall(method);
  }
}

function appState(d: CoreHost, c: Conn, p: Record<string, unknown>) {
  if (c.network || c.caller.kind !== 'person' || c.client !== 'electron')
    throw refused({ gate: 'app', reason: "app.state is the Mac app's own call, on this machine's socket" });
  if (typeof p.version !== 'string' || !p.version) throw invalidParams("version is the app's version", 'version');
  d.admin.nodeUpdate.appReported(c, p.version, p.update);
  return {};
}

/** The install window's session: no agent's, as a shell is the person's. */
const INSTALL_FX = {
  name: '(install)',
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

/** tools.install: a window that prints the tool's fix and runs until `endInstall` ends it; a running one is answered again. */
export function installTool(d: CoreHost, p: Record<string, unknown>): unknown {
  const tool = p.tool;
  if (tool !== 'claude' && tool !== 'codex' && tool !== 'git' && tool !== 'gh')
    throw badRequest('tool is claude, codex, git or gh', 'tool');
  const was = installOf(d, tool);
  if (was && !was.ended) return { tool, terminal: was.terminal, host: 'fake' };
  const vendor = d.admin.vendors.find((v) => v.binary === tool && !v.installed);
  const fix = missingTools(d).find((m) => m.tool === tool)?.fix ?? vendor?.fix;
  if (!fix) throw new Failure('not_found', `${tool} is not missing`, { what: 'tool', name: tool });
  if (was) d.script.closeShell(was.terminal); // an ended run's window gives way to the new one
  const terminal = `%sh${++d.script.shellCount}`;
  d.script.shells.set(terminal, {
    ...newSession(INSTALL_FX, d.iso()),
    handle: terminal,
    lines: [`$ ${fix}`],
    hasTerminal: true,
    open: false,
  });
  d.script.installs.set(tool, { terminal, ended: false });
  return { tool, terminal, host: 'fake' };
}

/** Ends a tool's running install: a failed one's window says so and stays; on success the window closes and the tool is installed. */
export function endInstall(d: CoreHost, tool: string, { ok }: { ok: boolean }): void {
  const run = installOf(d, tool);
  if (!run || run.ended) throw new Error(`no install of ${tool} is running`);
  run.ended = true;
  if (!ok) {
    d.script.shells.get(run.terminal)!.lines.push('', 'Failed (exit 1).');
    return;
  }
  d.script.closeShell(run.terminal);
  d.admin.missingTools = d.admin.missingTools.filter((m) => m.tool !== tool);
  const vendor = d.admin.vendors.find((v) => v.binary === tool);
  if (vendor) vendor.installed = true;
}

export function daemonStatus(d: CoreHost) {
  return statusReply({
    sessions: d.sessions,
    unread: d.inbox.unread(),
    startedAt: d.iso(),
    needs: d.admin.machineNeeds,
    keepAwake: d.admin.keepAwake(),
    paused: d.admin.paused,
    startsHeld: d.admin.startsHeld(),
    missing: withInstall(d, missingTools(d)),
    vendors: withInstall(d, d.admin.vendors),
    githubRemote: d.script.githubRemote,
    health: healthWith(d.admin.health, d.admin.paused ? [] : d.admin.machineNeeds),
    weeks: weeksOf({ nowIso: d.iso(), ...seatsOf(d.accounts) }),
    relayPages: d.relayPages,
    diskFree: d.knobs.diskFree,
  });
}

/** A tool's install window while its shell is open. */
function installOf(d: CoreHost, tool: string): { terminal: string; ended: boolean } | undefined {
  const run = d.script.installs.get(tool);
  return run && d.script.shells.has(run.terminal) ? run : undefined;
}

/** DaemonStatus' install on each missing tool and each vendor not installed, while its window is open. */
function withInstall<T extends { tool?: string; binary?: string; installed?: boolean }>(d: CoreHost, rows: readonly T[]): T[] {
  return rows.map((r) => {
    const run = r.installed ? undefined : installOf(d, (r.tool ?? r.binary)!);
    return run ? { ...r, install: { ...run } } : r;
  });
}

/** missing_tools: the seeded ones, and codex while it is not installed and an account uses it. */
function missingTools(d: CoreHost): { tool: string; fix: string }[] {
  const codex = d.admin.vendors.find((v) => v.vendor === 'codex' && !v.installed);
  const used = codex && d.accounts.list().accounts.some((a) => a.vendor === 'codex');
  return used ? [...d.admin.missingTools, { tool: 'codex', fix: codex.fix }] : d.admin.missingTools;
}
