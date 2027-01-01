// Machines for Settings › Devices: a Mac holding the site workspace, one of whose agents it cannot run (its app a release newer than the
// master's), a server, a Mac on the master's build, a Mac offline since a while ago, and another Mac. The master's own Mac stays first,
// with the seeded phones after.
import type { MachineNeed, SlowSpell } from '@handline/contract';
import type { FakeDaemon } from '#src/daemon.ts';
import { needItem } from '#src/disklow.ts';
import { LOGIN_SEEDS } from '#src/seeds-logins.ts';
import { RUNS_ON_SEEDS } from '#src/seeds-runs-on.ts';
import { AGENTS } from '#src/fixtures.ts';
import { holdPlaced } from '#src/heldon.ts';
import { newSession } from '#src/session.ts';
import { githubOf } from '#src/modules.ts';
import { RUNNER_NODE, SELF_NODE } from '#src/usage.ts';
import type { Lent } from '#src/lentnode.ts';
import { identOf, OWNER } from '#src/names.ts';

type Seed = (d: FakeDaemon) => void;

const ago = (min: number) => new Date(Date.now() - min * 60_000).toISOString();

/** The site workspace on a machine, with its agents. */
function siteOn(d: FakeDaemon, node: string, agents: string[]) {
  for (const name of agents)
    d.sessions.set(name, newSession({ ...AGENTS[0], name, task: null, session: null, worktree: `/work/${name}`, branch: name }, d.iso()));
  d.spaces.putOn('site', node);
}

/** A spell of slow requests on the master, as the daemon says it. */
const slowSeed =
  (causes: ('busy' | 'locked' | 'handline')[], programs: string[]): Seed =>
  (d) => {
    const need = {
      kind: 'slow' as const,
      since: ago(6),
      text: 'mac: Handline is slow',
      slow: { device: 'mac', seconds: 4.1, causes, programs },
    };
    d.admin.machineNeeds = [need];
    d.admin.slowSpells = [spellOf(need.since, need.slow)];
    d.emit('for_you', 'for_you.opened', { title: need.text, data: needItem(need) });
  };

/** The spell behind that need, still on, its first, worst and latest minute alike. */
function spellOf(since: string, { seconds, causes, programs }: NonNullable<MachineNeed['slow']>): SlowSpell {
  const minute = {
    at: since,
    load: 12.3,
    cores: 10,
    daemon_cpu_pct: 8,
    slow_tick: '',
    locked: causes.includes('locked') ? 3 : 0,
    top: programs.map((name) => ({ name, cpu: 90 })),
    methods: [{ method: 'tasks.list', n: 12, avg_ms: Math.round(seconds * 1000), max_ms: Math.round(seconds * 2000) }],
  };
  return {
    id: 1,
    started_at: since,
    last_slow_at: ago(0),
    ended_at: null,
    quiet: false,
    seconds,
    causes,
    programs,
    start: minute,
    worst: minute,
    latest: minute,
    worst_seconds: seconds,
    profile: '',
  };
}

/** What stops the site agents on a machine where the one account logged in, beta, is left out by their workspace's rule. */
const notInRule = () =>
  ({
    kind: 'account',
    text: 'None of their accounts can start here',
    detail: "Not in the workspace's accounts rule: review",
    account: 'beta',
    cause: 'rule',
    workspace: identOf('site').workspace,
  }) as const;

/** The page on a shared MacBook Air that joined, its link and network as `lent` says, its limit on cellular data on or off. */
const onLimitedMac =
  (lent: Lent, { limit } = { limit: true }): Seed =>
  (d) => {
    d.admin.lend({ id: 'd-air', name: 'MacBook Air', kind: 'mac', lent });
    d.admin.shares.set({ key: 'share', node: 'n-d-air' }, 'team', OWNER);
    d.admin.setNode({ node: 'n-d-air', key: 'cellular_limit', value: limit }, () => null);
    d.pairing.here = 'd-air';
  };

/** The ones `all` leaves out: each is a board of its own. */
export const DEVICE_BY_NAME = [
  'alone',
  'low-disk',
  'cluster3',
  'owner-update',
  'device-asks',
  'screen-login',
  'move-fails',
  'device-fails',
  'action-fails',
  'settled-elsewhere',
  'limit-relay',
  'limit-cellular',
  'limit-cellular-off',
  'limit-low-data',
  'limit-relay-cellular',
  'copy-update',
  'invites',
  'tool-too-old-unavailable',
  'tool-too-old-waiting',
  'tool-too-old-updating',
  'tool-too-old-failed',
  'tool-too-old-failed-manual',
];

export const DEVICE_SEED_EXCLUSIONS = Object.keys({ ...LOGIN_SEEDS, ...RUNS_ON_SEEDS });

export const DEVICE_SEEDS: Record<string, Seed> = {
  ...LOGIN_SEEDS,
  /** A shared Mac whose build is too old to open the board (HANDLINE_FAKE_SEEDS=all,copy-update): its copy needs an update. */
  'copy-update': (d) => {
    d.admin.lend({ id: 'd-old', name: 'Old MacBook', kind: 'mac', lent: { version: '0.41.0' } });
    d.admin.shares.set({ key: 'share', node: 'n-d-old' }, 'team', OWNER);
  },
  /** Each state a Mac says it is limited in (HANDLINE_FAKE_SEEDS=all,limit-relay): on the relay, on cellular data with the limit on
   *  and off, in Low Data Mode, and on the relay over cellular data. */
  'limit-relay': onLimitedMac({ relayed: true }),
  'limit-cellular': onLimitedMac({ metered: 'cellular' }),
  'limit-cellular-off': onLimitedMac({ metered: 'cellular' }, { limit: false }),
  'limit-low-data': onLimitedMac({ metered: 'low_data' }),
  'limit-relay-cellular': onLimitedMac({ relayed: true, metered: 'cellular' }),
  ...RUNS_ON_SEEDS,
  /** One Mac and nobody else: no paired device, stale ones included, so the device, team and sign-in screens stay out of the way. */
  alone: (d) => Array.from({ length: 14 }, (_, i) => `d${i + 1}`).forEach((id) => d.admin.revoke(id)),
  'device-asks': (d) => d.deviceAsks.seed(),
  /** The devices, with the second device.revoke and the second proposal.decide done and then refused as settled on iPhone: Remove all, Allow all and Deny all end "1 already ... on iPhone". */
  'settled-elsewhere': (d) => {
    DEVICE_SEEDS.devices?.(d);
    d.knobs.settleSecondOn(['device.revoke', 'proposal.decide']);
  },
  /** The devices, with a start the MacBook's CPU limit holds: the status bar's line names it. */
  'machine-hold': (d) => {
    DEVICE_SEEDS.devices(d);
    d.admin.health = {
      level: 'held',
      text: '1 agent waits: MacBook is at its CPU limit',
      since: ago(2),
      kind: 'machine',
      machine: 'n-d-laptop',
      count: 1,
    };
  },
  /** The master's disk under 10 GB, as the daemon says it: the bar's line, the warning in Requests and the device page. */
  'low-disk': (d) => {
    const need = { kind: 'disk' as const, since: ago(2), text: 'mac: disk low, 7.4 GB free' };
    d.knobs.diskFree = 7.4 * 2 ** 30;
    d.admin.machineNeeds = [need];
    d.emit('for_you', 'for_you.opened', { title: need.text, data: needItem(need) });
  },
  /** Handline slow for some minutes, one seed a cause: the bar's line, the warning in Requests and the device page. */
  slow: slowSeed(['busy'], ['go', 'node', 'XprotectService']),
  'slow-locked': slowSeed(['locked'], []),
  'slow-handline': slowSeed(['handline'], []),
  /** An account at its usage limit holds a start while the week, all accounts together, is on pace. */
  'account-hold': (d) => {
    d.admin.health = { level: 'held', text: '2 agents wait for an account: a usage limit', since: ago(2), kind: 'account', count: 2 };
  },
  /** The person's GitHub, connected on this Mac and on another device. */
  github: (d) => {
    const at = (machine: string) => ({ person: OWNER, login: 'octo-fake', name: 'Octo Fake', machine });
    githubOf(d).connections = [at(SELF_NODE), at(RUNNER_NODE)];
  },
  devices: (d) => {
    d.admin.lend({
      id: 'd-studio',
      name: 'Studio',
      kind: 'mac',
      lent: {
        battery: false,
        blockers: [{ ...notInRule(), agents: ['site.docs'] }],
        app: { version: '0.44.0', ready: '' },
      },
    });
    d.admin.lend({
      id: 'd-build',
      name: 'build-server',
      kind: 'server',
    });
    d.admin.lend({ id: 'd-laptop', name: 'MacBook', kind: 'mac', lent: { mem_pct: 94 } });
    d.admin.lend({
      id: 'd-mini',
      name: 'old-mini',
      kind: 'mac',
      connected: false,
      lent: { online: false, last_seen: ago(48) },
    });
    d.admin.lend({ id: 'd-air', name: 'Air', kind: 'mac' });
    siteOn(d, RUNNER_NODE, ['site', 'site.docs']);
    holdPlaced(d);
  },
  /** An Air whose update stopped (disk full) and a Pro that did not become main, each kept on its machine until dismissed. */
  'device-fails': (d) => {
    DEVICE_SEEDS.cluster3?.(d);
    const { actions } = d.admin.nodeUpdate;
    actions.begin('update', 'n-d-air', 'preparing');
    actions.end('update', 'n-d-air', {
      state: 'failed',
      said: 'disk full',
    });
    actions.begin('make_main', 'n-d-pro', 'asked');
    actions.end('make_main', 'n-d-pro', { state: 'failed', said: 'it went offline' });
  },
  /** A device that did not connect, a logged-out account to fail a login on (a wrong code), and a GitHub sign-in that fails. */
  'action-fails': (d) => {
    DEVICE_SEEDS.cluster3?.(d);
    d.pairing.failedTry('The link was for another network.');
    githubOf(d).failWith = 'GitHub refused the sign-in.';
  },
  /** The site workspace's move stopped at the clone: its row and its Move window say so until the next try. */
  'move-fails': (d) => {
    d.spaces.moves.failWith(identOf('site').workspace, { stage: 'clone', said: 'MacBook Air already has a folder at ~/work/site.' });
  },
  /** The page is the owner's on a MacBook Pro away from the main computer, which has a release to take: an Air with an agent at work, a
   *  Studio offline. */
  'owner-update': (d) => {
    const mac = (id: string, name: string, lent: Lent) => d.admin.lend({ id, name, kind: 'mac', lent });
    const agents = (working: number) => ({ working, total: 1, keys: [] });
    mac('d-pro', 'MacBook Pro', { agents: agents(0), app: { version: '0.43.0', ready: '0.44.0' } });
    mac('d-air', 'MacBook Air', { agents: agents(1) });
    mac('d-studio', 'Studio', { online: false, last_seen: ago(48) });
    d.pairing.here = 'd-pro';
  },
  /** Three computers for the device list: this Mac, an Air where some agents cannot start, a Pro where none can
   *  (HANDLINE_FAKE_SEEDS=cluster3). */
  cluster3: (d) => {
    const site = ['site', 'site.docs', 'site.web', 'site.copy', 'site.api', 'site.test'];
    siteOn(d, 'n-d-air', site);
    d.admin.lend({
      id: 'd-air',
      name: 'MacBook Air',
      kind: 'mac',
      lent: {
        blockers: [
          { ...notInRule(), agents: site.slice(0, 5) },
          { kind: 'copy', text: 'Commits only on MacBook Air', detail: 'Copied once it connects directly' },
          { kind: 'load', text: 'At its CPU limit', agents: site.slice(5, 6) },
        ],
      },
    });
    d.admin.lend({
      id: 'd-pro',
      name: 'MacBook Pro',
      kind: 'mac',
      lent: {
        blockers: [
          { kind: 'login', text: 'No Claude login', vendor: 'claude', all: true, agents: AGENTS.slice(0, 2).map((a) => a.name) },
          { kind: 'cli', text: 'codex not installed', vendor: 'codex', agents: AGENTS.slice(2).map((a) => a.name) },
        ],
      },
    });
    d.spaces.putOn('handline', 'n-d-pro');
  },
  /** An Air whose Codex is too old for its agents' model while the main computer's is newer (HANDLINE_FAKE_SEEDS=all,tool-too-old). */
  'tool-too-old': (d) => {
    const site = ['site', 'site.docs', 'site.web'];
    siteOn(d, 'n-d-air', site);
    d.admin.lend({
      id: 'd-air',
      name: 'MacBook Air',
      kind: 'mac',
      lent: {
        blockers: [
          {
            kind: 'cli_old',
            text: 'Codex 0.157.1 is too old',
            detail: 'Cannot run gpt-6.1-terra',
            vendor: 'codex',
            agents: ['site'],
            can_update: true,
            all: true,
          },
        ],
      },
    });
    const held = d.sessions.get('site');
    if (held)
      held.fx.view = {
        ...held.fx.view,
        tool_update: { reason: 'cli_old', node: 'n-d-air', device: 'd-air', device_name: 'MacBook Air', vendor: 'codex', can_update: true },
      };
    for (const name of ['site.docs', 'site.web']) {
      const busy = d.sessions.get(name);
      if (busy) {
        busy.fx.model = 'gpt-6-luna';
        busy.open = true;
        busy.state = 'running';
        busy.node = 'n-d-air';
      }
    }
  },
  'tool-too-old-unavailable': (d) => {
    DEVICE_SEEDS['tool-too-old']?.(d);
    const node = d.admin.lent.get('d-air');
    const blocker = node?.row.blockers?.find((b) => b.kind === 'cli_old');
    if (blocker) blocker.can_update = false;
    const held = d.sessions.get('site');
    if (held?.fx.view?.tool_update) held.fx.view.tool_update.can_update = false;
  },
  'tool-too-old-waiting': (d) => {
    DEVICE_SEEDS['tool-too-old']?.(d);
    d.admin.nodeUpdate.actions.begin('cli_update', 'n-d-air:codex', 'waiting');
    d.admin.nodeUpdate.actions.count('cli_update', 'n-d-air:codex', { done: 0, of: 2 });
    const held = d.sessions.get('site');
    if (held?.fx.view?.tool_update) held.fx.view.tool_update.action = d.admin.cliUpdate.listed('n-d-air', 'codex');
  },
  'tool-too-old-updating': (d) => {
    DEVICE_SEEDS['tool-too-old-waiting']?.(d);
    d.admin.nodeUpdate.actions.stage('cli_update', 'n-d-air:codex', 'updating');
    const held = d.sessions.get('site');
    if (held?.fx.view?.tool_update) held.fx.view.tool_update.action = d.admin.cliUpdate.listed('n-d-air', 'codex');
  },
  'tool-too-old-failed': (d) => {
    DEVICE_SEEDS['tool-too-old-updating']?.(d);
    d.admin.cliUpdate.finish('n-d-air', 'codex', {
      said: 'The update command failed',
      command: '/opt/homebrew/bin/brew upgrade codex',
      output: 'Update failed',
    });
  },
  'tool-too-old-failed-manual': (d) => {
    DEVICE_SEEDS['tool-too-old-updating']?.(d);
    d.admin.cliUpdate.finish('n-d-air', 'codex', { said: 'Installed in a way Handline does not update', command: '', output: '' });
  },
  /** People (HANDLINE_FAKE_SEEDS=all,people): the owner named, a member with a Mac here in the handline office, one task
   *  waiting each way between them, a member here on a phone, and an invite link still open. */
  people: (d) => {
    d.people.call('person.rename', { name: 'Alex Park' }, OWNER);
    const mina = d.people.add({ display_name: 'Mina Lee', role: 'member', office: identOf('handline').workspace });
    d.people.add({ display_name: 'Sam Cho', role: 'member', office: 'phone' });
    const at = ago(30);
    d.admin.join({
      id: 'd-mina',
      name: 'Mina MacBook',
      role: 'member',
      created: at,
      last_seen: at,
      connected: true,
      push: false,
      kind: 'mac',
      person: mina,
    });
    d.pairing.signin.signedIn = true;
    d.people.call('person.invite', { role: 'member' }, OWNER);
    const agent = 'handline.architect'; // local-ref-ok: a fixture agent name
    const asked = { my_request: true, to: agent, state: 'doing' as const, body: '' };
    d.tasks.seed({ ...asked, id: 9601, from: OWNER, requested_by: OWNER, title: 'Group the bell by agent', created: ago(90) });
    d.tasks.seed({ ...asked, id: 9602, from: mina, title: 'Print the weekly report as a PDF', created: ago(50) });
    d.tasks.seed({ ...asked, id: 9603, from: agent, requested_by: mina, title: 'Keep the sidebar width', created: ago(20) });
    const turn = (on: string, by: string, ask: string) => ({
      acting: on,
      turns: [{ agent: on, ask, comment: null, by, since: ago(10), on_pass: null, evidence: null, edited: null, earlier: [] }],
    });
    const open = { to: agent, state: 'doing' as const, body: '' };
    const [toOwner, toMina] = [turn(OWNER, mina, 'Which of the two titles?'), turn(mina, OWNER, 'Is the report right for you?')];
    d.tasks.seed({ ...open, ...toOwner, id: 9604, from: mina, title: 'Name the weekly report', created: ago(40) });
    d.tasks.seed({ ...open, ...toMina, id: 9605, from: OWNER, title: 'Check the report before it goes out', created: ago(30) });
  },
  /** Invites (HANDLINE_FAKE_SEEDS=all,invites): the owner named and signed in, one invite link that ran out and one never made. */
  invites: (d) => {
    d.people.call('person.rename', { name: 'Alex Park' }, OWNER);
    d.pairing.signin.signedIn = true;
    d.people.addInvite('expired', 'member');
    d.people.addInvite('failed', 'member');
  },
  /** Placement (HANDLINE_FAKE_SEEDS=all,placement): a member with two accounts of her own and no account_split yet, so her rows carry
   *  placement_ask until she answers (setting.set account_split with person). */
  placement: (d) => {
    const mina =
      d.people.list().people.find((p) => p.display_name === 'Mina Lee')?.key ?? d.people.add({ display_name: 'Mina Lee', role: 'member' });
    const accepted = (said: string, extra?: object) => ({ accepted: true, said, ...extra });
    for (const account of ['mina-work', 'mina-home']) d.accounts.memberCall(mina, 'account.add', { p: { account }, accepted });
  },
  /** Sharing (HANDLINE_FAKE_SEEDS=all,sharing): two Macs of the owner, one shared with the team and one not, and a member's Mac shared
   *  by her, which the owner cannot change. */
  sharing: (d) => {
    const mina =
      d.people.list().people.find((p) => p.display_name === 'Mina Lee')?.key ?? d.people.add({ display_name: 'Mina Lee', role: 'member' });
    d.admin.lend({ id: 'd-share-mini', name: 'Mac mini', kind: 'mac' });
    d.admin.lend({ id: 'd-share-air', name: 'MacBook Air', kind: 'mac' });
    d.admin.lend({ id: 'd-share-mina', name: "Mina's MacBook", kind: 'mac', person: mina });
    d.admin.shares.set({ key: 'share', node: 'n-d-share-mini' }, 'team', OWNER);
    d.admin.shares.set({ key: 'share', node: 'n-d-share-mina' }, 'team', mina);
    const approved = true;
    d.admin.shares.decide('n-d-share-mina', approved, OWNER);
  },
  /** A move off a machine that is offline (HANDLINE_FAKE_SEEDS=all,move): handline on a MacBook Air offline since
   *  a while ago, site on a Mac mini On. */
  move: (d) => {
    d.admin.lend({
      id: 'd-mba',
      name: 'MacBook Air',
      kind: 'mac',
      connected: false,
      lent: { online: false, last_seen: ago(12) },
    });
    d.admin.lend({ id: 'd-mm', name: 'Mac mini', kind: 'mac' });
    d.spaces.putOn('handline', 'n-d-mba');
    d.spaces.putOn('site', 'n-d-mm');
  },
};
