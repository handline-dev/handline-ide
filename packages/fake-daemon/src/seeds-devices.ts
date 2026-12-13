// Machines for Settings › Devices: a Mac On holding the site workspace, one of whose agents it cannot run (its app a release newer than the
// master's), a server Off, a Mac on another build, a Mac offline since a while ago, and another Mac Off. The master's own Mac stays first,
// with the seeded phones after.
import type { FakeDaemon } from '#src/daemon.ts';
import { AGENTS } from '#src/fixtures.ts';
import { holdPlaced } from '#src/heldon.ts';
import { newSession } from '#src/session.ts';
import { RUNNER_NODE } from '#src/usage.ts';

type Seed = (d: FakeDaemon) => void;

const ago = (min: number) => new Date(Date.now() - min * 60_000).toISOString();

const BULK = [
  'Login page keeps the email',
  'Usage chart by week',
  'Faster task search',
  'Dark mode for the board',
  'Retry a failed push',
  'Trim the onboarding',
  'Device list sorts by load',
  'Export a task as Markdown',
];

export const DEVICE_SEEDS: Record<string, Seed> = {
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
  /** An account at its usage limit holds a start while the week, all accounts together, is on pace. */
  'account-hold': (d) => {
    d.admin.health = { level: 'held', text: '2 agents wait for an account: a usage limit', since: ago(2), kind: 'account', count: 2 };
  },
  devices: (d) => {
    d.admin.lend({
      id: 'd-studio',
      name: 'Studio',
      kind: 'mac',
      on: true,
      lent: {
        battery: false,
        lacks: [{ agent: 'site.docs', why: 'Studio: none of its accounts can start there' }],
        app: { version: '0.44.0', ready: '' },
      },
    });
    d.admin.lend({
      id: 'd-build',
      name: 'build-server',
      kind: 'server',
      on: false,
    });
    d.admin.lend({ id: 'd-laptop', name: 'MacBook', kind: 'mac', on: true, lent: { version: '1a2b3c4', mem_pct: 94 } });
    d.admin.lend({
      id: 'd-mini',
      name: 'old-mini',
      kind: 'mac',
      on: true,
      connected: false,
      lent: { online: false, last_seen: ago(48) },
    });
    d.admin.lend({ id: 'd-air', name: 'Air', kind: 'mac', on: false });
    for (const name of ['site', 'site.docs'])
      d.sessions.set(name, newSession({ ...AGENTS[0], name, task: null, session: null, worktree: `/work/${name}`, branch: name }, d.iso()));
    d.spaces.putOn('site', RUNNER_NODE);
    holdPlaced(d);
  },
  /** Three computers for the device list: this Mac On, an Air On whose last push failed, a Pro Off with no Claude login
   *  (HANDLINE_FAKE_SEEDS=cluster3). */
  cluster3: (d) => {
    d.admin.lend({
      id: 'd-air',
      name: 'MacBook Air',
      kind: 'mac',
      on: true,
      lent: { blockers: [{ kind: 'push', text: "Can't push to handline-ide: Permission denied (publickey)" }] },
    });
    d.admin.lend({
      id: 'd-pro',
      name: 'MacBook Pro',
      kind: 'mac',
      on: false,
      lent: { blockers: [{ kind: 'login', text: 'No Claude login' }] },
    });
    d.spaces.putOn('handline', 'n-d-pro');
  },
  /** A MacBook Pro back as a runner holding the board it set aside as master (HANDLINE_FAKE_SEEDS=all,set-aside). */
  'set-aside': (d) => {
    d.admin.lend({ id: 'd-pro', name: 'MacBook Pro', kind: 'mac', on: true, lent: { set_aside: { since: ago(90), master: 2 } } });
    const t = 'Shorten the release notes';
    d.admin.asides.keep('d-pro', {
      board: 'db.set-aside-1.sqlite',
      split: { at: ago(180), tasks: 120, comments: 900, requests: 4000 },
      items: [
        {
          kind: 'task',
          id: 121,
          at: ago(170),
          who: 'lead',
          to: 'docs',
          task: 121,
          task_title: t,
          task_here: null,
          text: 'Cut each entry to one line.',
        },
        {
          kind: 'comment',
          id: 901,
          at: ago(160),
          who: 'docs',
          task: 121,
          task_title: t,
          task_here: null,
          text: 'Down to 12 lines; two entries merged.',
        },
        { kind: 'done', id: 121, at: ago(140), who: 'docs', task: 121, task_title: t, task_here: null, text: 'a1b2c3d pushed' },
        {
          kind: 'comment',
          id: 902,
          at: ago(150),
          who: 'web',
          task: 88,
          task_title: 'Settings search finds agents',
          task_here: 88,
          text: 'Search now matches agent roles too.',
        },
        { kind: 'say', id: 4001, at: ago(130), who: 'human', to: 'lead', task_here: null, text: 'Ship the notes after the build passes.' },
        // A long split: many tasks, each with a run of comments.
        ...BULK.flatMap((title, i) =>
          Array.from({ length: 3 + (i % 5) }, (_, j) => ({
            kind: 'comment' as const,
            id: 1000 + i * 10 + j,
            at: ago(120 - i * 5 - j),
            who: ['web', 'api', 'docs'][j % 3] ?? 'web',
            task: 200 + i,
            task_title: title,
            task_here: 200 + i,
            text: `Step ${j + 1} of ${title.toLowerCase()} is in.`,
          })),
        ),
      ],
    });
  },
  /** A move off a machine that is offline, and the Move offer (HANDLINE_FAKE_SEEDS=all,move): handline on a MacBook Air offline since
   *  a while ago, site on a Mac mini On that runs full, which the offer marks. */
  move: (d) => {
    d.admin.lend({
      id: 'd-mba',
      name: 'MacBook Air',
      kind: 'mac',
      on: true,
      connected: false,
      lent: { online: false, last_seen: ago(12) },
    });
    d.admin.lend({ id: 'd-mm', name: 'Mac mini', kind: 'mac', on: true, lent: { move_offer: true } });
    d.admin.set({ move_offer: true });
    d.spaces.putOn('handline', 'n-d-mba');
    d.spaces.putOn('site', 'n-d-mm');
  },
};
