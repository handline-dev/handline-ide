// The fake daemon's read-mostly admin surface: the stats windows, the usage outlook, the home settings, and the repos
// and worktrees (worktrees.ts).
import { FakeNodeLimits } from '#src/nodelimits.ts';
import { loadOf, masterDevice, pairedDevices } from '#src/deviceload.ts';
import { FakeNodeUpdate } from '#src/nodeupdate.ts';
import { blockersOf, MASTER_VERSION, type Lent } from '#src/lentnode.ts';
import { Overrides } from '#src/overrides.ts';
import { OWNER } from '#src/names.ts';
import {
  type ConnectionAddresses,
  type Device,
  type MachineNeed,
  type SlowSpell,
  type Settings,
  type SettingsChanges,
  type Timestamp,
  type Node,
} from '@handline/contract';
import { Failure, badRequest, settledGone } from '#src/errors.ts';
import { moveSideIn, reachIn } from '#src/reach.ts';
import { deviceCall } from '#src/devicecalls.ts';
import { FakeCliUpdate, type CliDevices } from '#src/cliupdate.ts';
import { deviceList, type Asker } from '#src/devicemay.ts';
import { AGENTS, statsOf } from '#src/usage.ts';
import { FakeWorktrees } from '#src/worktrees.ts';
import { FakePrefs, type PrefsHost } from '#src/prefs.ts';
import { FakeShare } from '#src/share.ts';
import type { FakePairing, RemovalActor } from '#src/pairing.ts';
import { DEFAULTS, EFFORTS } from '#src/settings-defaults.ts';
import type { Session } from '#src/session.ts';

type Accepted = (said: string) => unknown;

/** The methods this answers. */
const ADMIN =
  /^(stats\.|connection\.addresses|settings\.get$|lease\.get|run\.(list|set|remove)|devices?\.(list|revoke|update|update_cli|install_cli|cli_update|make_master|rename|notices|push_token)|daemon\.(pause|resume|slow)|task\.send_now)/;

export class FakeAdmin {
  readonly worktrees: FakeWorktrees;
  readonly prefs: FakePrefs;
  private now: () => Timestamp;
  private pairing: FakePairing;
  private on: boolean;
  private values: Settings['values'] = structuredClone(DEFAULTS);
  readonly overrides: Overrides;
  private devices: Device[] = pairedDevices();

  /** DaemonStatus.health, absent while null. */
  health: object | null = null;

  /** The machine's own needs-you items in daemon.status (a full disk). */
  machineNeeds: MachineNeed[] = [];

  /** daemon.slow: the spells of slow requests kept, newest first. */
  slowSpells: SlowSpell[] = [];

  /** DaemonStatus.missing_tools: the tools agents need that this machine lacks; the first-run seed sets them. */
  missingTools: { tool: string; fix: string }[] = [];
  /** DaemonStatus.vendors: what agents can run with here, installed or not; a test marks one missing. */
  vendors: { vendor: string; binary: string; installed: boolean; fix: string }[] = [
    { vendor: 'claude', binary: 'claude', installed: true, fix: 'npm install -g @anthropic-ai/claude-code' },
    {
      vendor: 'codex',
      binary: 'codex',
      installed: false,
      fix: 'curl -fsSL https://chatgpt.com/codex/install.sh | CODEX_NON_INTERACTIVE=1 sh',
    },
  ];

  /** daemon.status starts_held: the hold. */
  startsHeld = (): 'hold' | null => (this.paused ? 'hold' : null);

  /** daemon.pause on this machine (DaemonStatus.paused), null while new work runs. */
  paused: { since: Timestamp; until: null; machine: { id: string; name: string } } | null = null;

  /** `on` false is a daemon that does not serve stats or settings: it lists none of their methods. */
  /** The agents whose workspace is on a node: the only ones its node.status blockers name. */
  private agentsOn: (node: string) => string[];
  /** node.status workspaces of a node. */
  readonly workspacesOn: (node: string) => number;
  /** A lent machine's Update. */
  readonly nodeUpdate: FakeNodeUpdate;
  /** The machines' updates of a vendor's CLI. */
  readonly cliUpdate: FakeCliUpdate;
  constructor({
    now,
    on,
    host,
    pairing,
    agentsOn,
    workspacesOn,
    agentOf,
  }: {
    now: () => Timestamp;
    on: boolean;
    host: PrefsHost;
    pairing: FakePairing;
    agentsOn: (node: string) => string[];
    workspacesOn: (node: string) => number;
    agentOf: (agent: string) => string;
  }) {
    this.overrides = new Overrides(agentOf);
    this.pairing = pairing;
    this.agentsOn = agentsOn;
    this.workspacesOn = workspacesOn;
    this.now = now;
    this.on = on;
    this.worktrees = new FakeWorktrees(
      on,
      () => this.projectsFolder(),
      (m) => this.reach(m),
    );
    this.prefs = new FakePrefs(host, now);
    this.nodeUpdate = new FakeNodeUpdate(() => host.emit('nodes', 'nodes.changed', { data: {} }), this.nodeName);
    this.cliUpdate = new FakeCliUpdate(
      this.nodeUpdate.actions,
      () => this.nodeUpdate.restartMs,
      (node, vendor, updated) => {
        if (updated) {
          const lent = [...this.lent.values()].find((item) => item.node === node);
          if (lent?.row.blockers) lent.row.blockers = lent.row.blockers.filter((b) => b.kind !== 'cli_old' || b.vendor !== vendor);
        }
        const changed: string[] = [];
        for (const name of this.agentsOn(node)) {
          const session = host.sessions.get(name) as Session | undefined;
          const held = session?.fx.view?.tool_update;
          if (!session || !held || held.node !== node || held.vendor !== vendor) continue;
          const action = this.cliUpdate.listed(node, vendor);
          session.fx.view = { ...session.fx.view, tool_update: updated ? null : { ...held, action } };
          changed.push(name);
        }
        host.emit('nodes', 'nodes.changed', { data: {} });
        if (changed.length) host.changeLater(() => {}, changed);
      },
    );
  }

  /** Whether the daemon lists this method. */
  lists = (name: string): boolean => (this.on || !ADMIN.test(name)) && this.worktrees.lists(name);

  /** Whether this class answers the method. */
  /** A device as the Device schema shows it, for an event. */
  device = (id: string): Record<string, unknown> => this.shares.rowFor(this.devices, this.lent, id);
  /** A device by its name, for the event of a rename. */
  deviceNamed = (name: string): Record<string, unknown> => ({ ...this.devices.find((d) => d.name === name) });
  /** Each machine's CPU and cellular limits, by device id, the master's own ('d-master') included. */
  readonly limits = new FakeNodeLimits(
    (node) => this.deviceOfNode(node),
    (device) => (device === 'd-master' ? OWNER : (this.devices.find((item) => item.id === device)?.person ?? undefined)),
  );
  /** The device lending node ('', local or m-fake the master's own), undefined for no machine. */
  private deviceOfNode = (node: string): string | undefined =>
    ['', 'local', 'm-fake'].includes(node) ? 'd-master' : [...this.lent].find(([, n]) => n.node === node)?.[0];
  /** A seeded lent machine's node: its id and what its row says beyond the defaults, by device id. */
  readonly lent = new Map<string, { node: string; row: Lent }>();
  /** Each machine's share, by node id. */
  readonly shares = new FakeShare(
    (node) => this.personOfNode(node),
    () => this.now(),
  );
  /** The person whose machine node is: the owner's for the master's own ('', local or m-fake), undefined for no machine. */
  personOfNode = (node: string): string | undefined =>
    ['', 'local', 'm-fake'].includes(node) ? OWNER : (this.devices.find((d) => this.lent.get(d.id)?.node === node)?.person ?? undefined);
  /** A seed's cluster name. */
  rename = (name: string) => void (this.values.cluster_name = name);
  /** hello's and node.status's cluster: its name and machines, the master's own and every one that joined. */
  cluster = (at: Timestamp) => ({ name: String(this.values.cluster_name), machines: 1 + this.lentNodes(at).length });
  /** node.status's rows of the machines that joined: a device with a node. */
  lentNodes = (at: Timestamp): Record<string, unknown>[] =>
    this.devices.flatMap((d, i) => {
      const n = this.lent.get(d.id);
      if (!n) return [];
      const version = n.row.version ?? MASTER_VERSION;
      const online = n.row.online !== false && d.connected;
      return [
        {
          id: n.node,
          person: d.person ?? OWNER,
          name: d.name,
          joined_at: at,
          last_seen: at,
          master_number: 1,
          master: false,
          self: false,
          on: true,
          device: d.id,
          cpu_limit_pct: this.limits.cpuOf(d.id),
          cellular_limit: this.limits.cellularOf(d.id),
          own_tasks: this.limits.ownOf(d.id),
          relayed: false,
          metered: null,
          cpu_hour_pct: ({ Studio: 91 } as Record<string, number>)[d.name] ?? 12,
          battery: null,
          app: null,
          ...loadOf(i + 1, { online }),
          ...n.row,
          online,
          // A machine with no workspace starts no agent: only the row of the work not copied from it is left.
          blockers: blockersOf(n.row, this.agentsOn(n.node))
            .filter((b) => b.kind === 'copy' || this.workspacesOn(n.node))
            .map((b) => {
              const action = b.kind === 'cli_old' && b.vendor ? this.cliUpdate.listed(n.node, b.vendor) : undefined;
              return action ? { ...b, update_action: action } : b;
            }),
          workspaces: this.workspacesOn(n.node),
          version,
          update_to: version === this.nodeUpdate.master ? null : this.nodeUpdate.master,
          updating: this.nodeUpdate.updating(n.node),
          ...this.nodeUpdate.lastActionOn(n.node),
        },
      ];
    });
  /** A seed's machine: a mac or server device, its person's (the owner's when none), and what its node row says
   * beyond the defaults. */
  lend(d: { id: string; name: string; kind: 'mac' | 'server'; connected?: boolean; lent?: Lent; person?: string }) {
    const at = this.now();
    this.devices.push({
      id: d.id,
      name: d.name,
      role: 'owner' as const,
      created: at,
      last_seen: at,
      connected: d.connected ?? true,
      push: false,
      kind: d.kind,
      person: d.person ?? OWNER,
    });
    this.lent.set(d.id, { node: `n-${d.id}`, row: { cli_installs: { claude: true, codex: true }, ...d.lent } });
  }
  /** A joined machine's name, its device's; the node id for any other. */
  nodeName = (node: string): string => this.devices.find((d) => this.lent.get(d.id)?.node === node)?.name ?? node;
  /** Whether node is a joined machine the main computer does not hear. */
  offline = (node: string): boolean =>
    this.devices.some((d) => this.lent.get(d.id)?.node === node && (this.lent.get(d.id)?.row.online === false || !d.connected));
  /** Devices bound to this person, including the owner's primary Mac. */
  approvers(person: string) {
    const devices = this.devices.filter((device) => device.person === person || (person === OWNER && !device.person));
    if (person === OWNER) devices.unshift(masterDevice(this.now()));
    return devices.flatMap(({ id, name, kind }) => (kind || this.pairing.hasDevice(id) ? [{ name, kind: kind ?? '' }] : []));
  }

  hasPairedDevice(person: string): boolean {
    return this.devices.some((device) => device.person === person);
  }

  deviceIdsOf(person: string): string[] {
    return this.devices.filter((device) => device.person === person).map(({ id }) => id);
  }

  revoke(device: unknown, remover?: RemovalActor): void {
    const index = this.devices.findIndex((row) => row.id === device);
    if (index < 0) throw new Failure('not_found', 'no such device', { what: 'device' });
    this.pairing.forget(device, remover);
    this.lent.delete(String(device));
    this.devices.splice(index, 1);
  }

  /** A device that joined or recovered an unused approval. */
  join(device: Device) {
    const existing = this.devices.find(({ id }) => id === device.id);
    if (existing) return existing;
    this.devices.push(device);
    return device;
  }
  owns = (name: string): boolean => ADMIN.test(name) || this.worktrees.owns(name) || this.prefs.owns(name);

  call(method: string, p: Record<string, unknown>, accepted: Accepted): unknown {
    if (this.worktrees.owns(method)) return this.worktrees.call(method, p);
    if (this.prefs.owns(method)) return this.prefs.call(method, p, accepted);
    if (method === 'device.update_cli' || method === 'device.install_cli' || method === 'device.cli_update') {
      const of = { devices: this.devices, lent: this.lent, at: this.now(), asker: p.asker as Asker, busy: p.busy as CliDevices['busy'] };
      return this.cliUpdate.call(of, { method, p }, accepted);
    }
    if (method.startsWith('device.')) return this.deviceCall(method, p, accepted);
    switch (method) {
      case 'stats.get':
        return statsOf(this.now(), p.window === '7d' ? '7d' : '24h');
      case 'daemon.slow':
        return { spells: this.slowSpells };
      case 'connection.addresses':
        return this.addresses();
      case 'settings.get':
        return this.overrides.read(this.settings(), p.agent);
      case 'lease.get':
        return this.leases();
      case 'run.list':
        return { runs: this.runs, presets: ['@build-test', '@simulator', '@browser'] };
      case 'run.set': {
        const scope = p.scope === 'workspace' ? String(p.workspace) : 'mac';
        const old = this.runs.find((r) => r.name === p.name && r.scope === scope);
        const run = {
          kind: `${scope}:${String(p.name)}`,
          name: String(p.name),
          scope,
          cmds: (p.cmds as string[]) ?? [],
          at_once: Number(p.at_once ?? 1),
          why: String(p.why ?? ''),
          set_by: 'human',
          set_at: this.now(),
          held: old?.held ?? [],
          waiting: old?.waiting ?? [],
        };
        this.runs = [...this.runs.filter((r) => r !== old), run];
        return accepted('Kept.');
      }
      case 'run.remove': {
        const scope = p.scope === 'workspace' ? String(p.workspace) : 'mac';
        if (!this.runs.some((r) => r.name === p.name && r.scope === scope)) throw settledGone('shared run', p.name);
        this.runs = this.runs.filter((r) => !(r.name === p.name && r.scope === scope));
        return accepted('Removed.');
      }
      case 'devices.list':
        return deviceList(
          { devices: this.devices, lent: this.lent, at: this.now(), asker: p.asker as Asker, shareOf: (node) => this.shares.rowOf(node) },
          this.nodeUpdate,
          this.pairing,
        );
      case 'daemon.pause':
        this.paused = { since: this.now(), until: null, machine: { id: 'm-fake', name: 'mac' } };
        return accepted('Paused.');
      case 'daemon.resume':
        this.paused = null;
        return accepted('Resumed.');
      case 'task.send_now':
        if (!this.paused) throw new Failure('refused', 'nothing is paused', { reason: 'not_paused' });
        return accepted(`T${String(p.task)} goes to its agent now.`);
      default:
        throw new Failure('refused', `the fake daemon does not serve ${method}`, { reason: 'unsupported', gate: 'unsupported' });
    }
  }

  /** setting.set of a machine's cpu_limit_pct, cellular_limit or own_tasks, by its node id ('' or m-fake the master's own); null (a reset) is the default CPU limit or the cellular limit on.
   * Answers the device it is lent by. */
  setNode({ node, key, value }: { node: string; key: string; value: unknown }, accepted: Accepted): { id: string; reply: unknown } {
    const id = this.deviceOfNode(node);
    if (!id) throw new Failure('not_found', `no such device: ${node}`, { what: 'device' });
    this.limits.set(id, key, value);
    return { id, reply: accepted('Set.') };
  }

  /** device.update, device.make_master, device.rename and device.notices. */
  private deviceCall = (method: string, p: Record<string, unknown>, accepted: Accepted): unknown =>
    deviceCall(
      {
        devices: this.devices,
        lent: this.lent,
        accepted,
        update: this.nodeUpdate,
        rows: () => this.lentNodes(this.now()) as unknown as Node[],
        shares: this.shares,
      },
      method,
      p,
    );

  /** The machine's addresses, which say whether each listens as the pairing's doors do. */
  addresses(): ConnectionAddresses {
    const chosen = this.values.network_addresses ?? null;
    return { addresses: this.pairing.addresses(chosen), network_addresses: chosen };
  }

  /** The keep_awake mode the settings say (DaemonStatus.keep_awake.mode). */
  keepAwake(): string {
    return this.values.keep_awake ?? 'off';
  }

  /** Shared runs (run.list): one of This Mac's held with one waiting, and one of a workspace's. */
  private runs = [
    {
      kind: 'mac:ios-build',
      name: 'ios-build',
      scope: 'mac',
      cmds: ['xcodebuild', '@simulator'],
      at_once: 1,
      why: 'One simulator build at a time keeps the fans down.',
      set_by: AGENTS[0],
      set_at: new Date(Date.now() - 3_600_000).toISOString(),
      held: [{ agent: AGENTS[1], since: new Date(Date.now() - 300_000).toISOString(), hold: false }],
      waiting: [{ agent: AGENTS[2], since: new Date(Date.now() - 120_000).toISOString(), position: 1 }],
    },
    {
      kind: 'w1:check',
      name: 'check',
      scope: 'w1',
      cmds: ['tools/check.sh'],
      at_once: 2,
      why: 'check.sh takes every core.',
      set_by: AGENTS[0],
      set_at: new Date(Date.now() - 7_200_000).toISOString(),
      held: [] as { agent: string; since: string; hold: boolean }[],
      waiting: [] as { agent: string; since: string; position: number; task?: number }[],
    },
  ];
  /** ios-build: the architect holds it, and the second agent waits, its ask blocking `task`. */
  waitForRun(task: number): void {
    this.runs[0].held = [{ agent: AGENTS[0], since: this.now(), hold: false }];
    this.runs[0].waiting = [{ agent: AGENTS[1], since: this.now(), position: 1, task }];
  }

  /** The shared runs as lease pools: who holds a turn and who waits. */
  leases() {
    return {
      kinds: this.runs.map((r) => ({
        kind: r.kind,
        max: r.at_once,
        held: r.held.map((h, i) => ({ lease: i + 1, agent: h.agent, since: h.since, hold: h.hold, pids: [] })),
        queue: r.waiting.map((w) => ({ ...w, says: `waiting for a turn at ${r.name}, number ${w.position} in line` })),
      })),
    };
  }

  projectsFolder = (): string => this.values.projects_folder as string;

  effortDefaults = () => {
    const { default_effort_claude, default_effort_codex } = this.values;
    return { default_effort_claude, default_effort_codex };
  };
  /** The recent_asks setting: on unless set off. */
  recentAsks = (): boolean => this.values.recent_asks !== false;

  /** The lent node a `machine` param names, null for the master's own; one not answering is refused. */
  reach = (machine: unknown): string | null => reachIn(machine, this.lentNodes(this.now()), this.devices);
  /** A machine a workspace.move names: its name and why it cannot take part now; undefined for an unknown node id. */
  moveSide = (node: string) => moveSideIn(node, { rows: this.lentNodes(this.now()), devices: this.devices, now: Date.parse(this.now()) });

  settings(): Settings {
    const values = structuredClone(this.values) as Record<string, unknown>;
    return {
      terminal_host: { choice: 'fake', available: ['fake'], health: 'ok' },
      listener: { enabled: false, bind: '127.0.0.1', encryption: 'none', fingerprint: null },
      trust_folders: [],
      hooks: { installed: true, accounts: [] },
      values,
    } as unknown as Settings;
  }

  set(changes: SettingsChanges): void {
    // As the real daemon does: a key the contract does not list is refused, so an app writing a key nobody listed fails its test.
    for (const key of Object.keys(changes)) if (!(key in DEFAULTS)) throw badRequest(`${key} is not a setting`, key);
    for (const [key, given] of Object.entries(changes)) {
      let value = given;
      if (key === 'cluster_name') {
        // as the daemon: trimmed, 1 to 40 characters (not UTF-16 units), no control or line-break character
        value = typeof value === 'string' ? value.trim() : value;
        if (
          typeof value !== 'string' ||
          !value ||
          [...value].length > 40 ||
          [...value].some((ch) => ch < ' ' || ch === '\u007f' || ch === '\u2028' || ch === '\u2029')
        )
          throw badRequest('cluster_name is a name of 1 to 40 characters on one line', 'cluster_name');
      }
      if (
        key === 'projects_folder' &&
        value !== null &&
        (typeof value !== 'string' || !value.startsWith('/') || [...value].some((ch) => ch < ' '))
      )
        throw badRequest('projects_folder is an absolute folder path', 'projects_folder');
      if (key.startsWith('default_effort_') && value !== null && !EFFORTS.includes(value as string))
        throw badRequest(`${key} is one of ${EFFORTS.join(', ')}`, key);
      if (key.startsWith('default_model_') && value !== null && (typeof value !== 'string' || !/^(?!-)[^\s'"]{1,100}$/.test(value)))
        throw badRequest(`${key} is a model name of at most 100 characters, no spaces, not starting with -`, key);
      const values = this.values as Record<string, unknown>;
      if (value === null) {
        values[key] = structuredClone(DEFAULTS[key as keyof typeof DEFAULTS]);
      } else values[key] = key === 'projects_folder' ? (value as string).replace(/(.)\/+$/, '$1') : value;
    }
  }
}
