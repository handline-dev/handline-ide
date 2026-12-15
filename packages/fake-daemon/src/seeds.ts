// Seeds a UI check needs that the first-load fixtures leave out: switch them on by name, in a test or at serve time.
import type { FakeDaemon } from '#src/daemon.ts';
import { endInstall, installTool } from '#src/core.ts';
import { task } from '#src/seedkit.ts';
import { CHAT_SEEDS, SEAT_BY_NAME } from '#src/seeds-chat.ts';
import { CLUSTER_SEEDS } from '#src/seeds-clusters.ts';
import { DEVICE_SEEDS } from '#src/seeds-devices.ts';
import { LEARNING_SEEDS } from '#src/seeds-learning.ts';
import { PROPOSAL_SEEDS } from '#src/seeds-proposals.ts';
import { REQUEST_SEEDS } from '#src/seeds-requests.ts';
import { SCHEDULE_SEEDS } from '#src/seeds-schedules.ts';
import { STORY_SEEDS } from '#src/seeds-story.ts';
import { LINE_SEEDS } from '#src/seeds-lines.ts';
import { TURN_SEEDS } from '#src/seeds-turns.ts';
import { TOWN_SEEDS } from '#src/seeds-town.ts';
import { PULL_SEEDS } from '#src/seeds-pulls.ts';
import { SWITCH_SEEDS } from '#src/seeds-switch.ts';

const ARCH = 'handline.architect';
const AUD = 'handline.auditor';
const ME = 'human';

type Seed = (d: FakeDaemon) => void;

const stall = ({
  d,
  kind,
  title,
  text,
  detail,
}: {
  d: FakeDaemon;
  kind: 'start_failed' | 'no_session' | 'trust';
  title: string;
  text: string;
  detail?: string;
}) => {
  const s = d.sessions.get(ARCH)!;
  s.state = 'stalled';
  const since = new Date(Date.now() - 5 * 60_000).toISOString();
  s.fx.view = {
    ...s.fx.view,
    status: { state: 'blocked', reason: 'stalled', text: `${title}: ${text}`, until: null, since, tasks: [] },
    needs_you: { kind, since, title, text, source: 'daemon', ...(detail ? { detail } : {}) },
  };
};

export const SEEDS: Record<string, Seed> = {
  /** An inbox card the daemon raised after its recovery failed, with an agent, so it offers Open terminal. */
  'inbox-terminal': (d) =>
    void d.inbox.add({
      kind: 'block',
      agent: AUD,
      title: 'Recovery failed: the agent did not come back',
      body: 'Every step the daemon could take was taken; the terminal is the last one.',
      fix: 'open_terminal',
    }),

  /** A Mac without the command line tools: git is missing, so adding a project asks to install it. */
  'no-git': (d) => void (d.admin.missingTools = [{ tool: 'git', fix: 'xcode-select --install' }]),

  /** A review: a task tagged review under the agent's own, a first comment naming two pictures, and a decision card asking for a look. */
  review: (d) => {
    const png = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==', 'base64');
    const [before, after] = [d.uploads.add('before.png', png), d.uploads.add('after.png', png)];
    d.tasks.seed({ id: 9301, from: ARCH, to: ME, title: 'Review: wider margin on the board', state: 'doing', tags: ['review'] });
    d.tasks.comment({
      p: { task: 9301, text: `Margin widened.\n![before](attachment:${before.id})\n![after](attachment:${after.id})` },
      op: 'add',
      person: ARCH,
    });
    d.inbox.add({ kind: 'decision', agent: ARCH, title: 'Review: wider margin on the board', body: 'Is this right?', task: 9301 });
  },

  /** A comment with five pasted pictures, two on one line and three each on their own: they fill a row and wrap (T9302). */
  pictures: (d) => {
    const png = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==', 'base64');
    const ids = [1, 2, 3, 4, 5].map((i) => d.uploads.add(`shot-${i}.png`, png).id);
    const ref = (i: number) => `![shot ${i + 1}](attachment:${ids[i]})`;
    d.tasks.seed({ id: 9302, from: ARCH, to: ME, title: 'Five screenshots of the board', state: 'doing' });
    d.tasks.comment({
      p: { task: 9302, text: `Here they are.\n${ref(0)} ${ref(1)}\n\n${ref(2)}\n\n${ref(3)}\n${ref(4)}` },
      op: 'add',
      person: ARCH,
    });
  },

  /** An open task given to the person, with its card in the architect's chat: the card then offers Open and Done. */
  'task-card': (d) => {
    d.tasks.seed({ id: 1695, from: ARCH, to: ME, title: 'Confirm the chat plan', state: 'doing' });
    d.chat.seedItem(ARCH, {
      at: new Date().toISOString(),
      kind: 'task_event',
      task_event: { event: 'opened', task: 1695, request: null, evidence: null, who: ARCH },
    });
  },

  /** `handline.auditor` idle at its prompt with a shell, a monitor and two subagents running behind it, and two servers. */
  background: (d) => {
    const s = d.sessions.get(AUD)!;
    const ago = (min: number) => new Date(Date.now() - min * 60_000).toISOString();
    s.fx.view = {
      ...s.fx.view,
      status: {
        state: 'idle',
        reason: 'background',
        text: 'tools/check.sh · Watch the deploy log for errors · Review the diff · Explore',
        until: null,
        since: ago(12),
        tasks: [],
      },
      background: [
        { kind: 'shell', label: 'tools/check.sh', since: ago(12) },
        { kind: 'monitor', label: 'Watch the deploy log for errors', since: ago(9) },
        { kind: 'subagent', label: 'Review the diff', since: ago(3), foreground: false },
        { kind: 'subagent', label: 'Explore', since: ago(0), foreground: true },
      ],
      servers: [
        { port: 5173, address: '127.0.0.1', command: 'node node_modules/.bin/vite', pid: 4101, since: ago(40) },
        { port: 8080, address: '0.0.0.0', command: 'python3 -m http.server 8080', pid: 4177, since: ago(6) },
      ],
    };
  },

  /** The architect at its prompt with a task in hand and check.sh running behind it: it waits on the run to carry on, so it is working. */
  'background-owed': (d) => {
    const s = d.sessions.get(ARCH)!;
    const since = new Date(Date.now() - 4 * 60_000).toISOString();
    s.fx.view = {
      ...s.fx.view,
      status: { state: 'running', reason: 'background', text: 'waiting for tools/check.sh', until: null, since, tasks: [] },
      background: [{ kind: 'shell', label: 'tools/check.sh', since }],
    };
    s.jobs = [
      {
        id: 'b7f2',
        type: 'shell',
        name: 'shell: tools/check.sh',
        started: Math.floor(Date.parse(since) / 1000),
        output: ['ok  go/internal/sessionrpc  4.112s', 'ok  go/scheduler/lifecycle  9.870s', 'running apps/web vitest…'],
      },
    ];
  },

  /** What waits on the founder, for the Requests view's first section and the bell: a decision, a question and a daemon warning. */
  'founder-turn': (d) => {
    d.tasks.seed({ id: 8635, from: ARCH, to: ME, title: 'Bell redesign: decision 2, a line for each pause', state: 'doing' });
    d.tasks.seed({ id: 8651, from: 'handline.ui', to: ME, title: 'Chat box in bash mode: which of two looks', state: 'doing' });
    d.inbox.add({ kind: 'decision', agent: ARCH, title: 'Bell redesign: decision 2, a line for each pause', body: 'A or B?', task: 8635 });
    d.inbox.add({ kind: 'ask', agent: 'handline.ui', title: 'Chat box in bash mode: which of two looks', body: 'Which one?', task: 8651 });
    d.tasks.warnings.push({
      task: null,
      title: 'gamma is not logged in: log in to put agents on it',
      kind: 'warning',
      source: 'machine',
      id: 'login:gamma',
      agent: null,
      ask: null,
      warning: { kind: 'login', account: 'gamma' },
      items: [],
      unread: 0,
      first_unread: null,
      last_at: new Date(Date.now() - 30 * 60_000).toISOString(),
    });
  },

  /** This machine is paused and holds T8642 from handline.auditor: its chat ends in the pause card. */
  paused: (d) => {
    d.admin.paused = { since: new Date(Date.now() - 20 * 60_000).toISOString(), until: null, machine: { id: 'm-fake', name: 'mac' } };
    d.tasks.seed({ id: 8642, from: ARCH, to: AUD, title: 'Audit the pause card', state: 'queued' });
    const s = d.sessions.get(AUD)!;
    s.fx.view = {
      ...s.fx.view,
      status: {
        state: 'waiting',
        reason: 'paused',
        text: 'Paused: new work waits',
        until: null,
        since: d.admin.paused.since,
        tasks: [8642],
      },
    };
  },

  /** handline.auditor is starting a session for its work: its chat foot says the daemon's words with the waking mark. */
  starting: (d) => {
    const s = d.sessions.get(AUD)!;
    s.state = 'queued';
    s.fx.view = {
      ...s.fx.view,
      status: { state: 'preparing', reason: 'work', text: 'Starting in a moment', until: null, since: null, tasks: [] },
    };
  },

  /** handline.auditor waits on a question with several choices: its chat ends in the prompt card. */
  question: (d) => {
    const s = d.sessions.get(AUD)!;
    s.prompt = {
      id: 'q-seed',
      agent: AUD,
      kind: 'question',
      tool: 'AskUserQuestion',
      command: null,
      reason: null,
      lines: ['Which checks should run before the push?', '1. Lint', '2. Unit tests', '3. Contract tests'],
      options: [
        { key: '1', label: 'Lint' },
        { key: '2', label: 'Unit tests', highlighted: true },
        { key: '3', label: 'Contract tests' },
        { key: 'esc', label: 'Cancel' },
      ],
      multi: true,
      since: new Date().toISOString(),
    };
  },

  /** 200 tasks, so a list has to scroll and page. */
  'tasks-200': (d) => {
    const states = ['queued', 'doing', 'done', 'draft'];
    for (let i = 0; i < 200; i++) {
      task(d, 6000 + i, {
        id: 6000 + i,
        from: ARCH,
        to: i % 2 ? AUD : 'handline.term-build',
        title: `Seeded task ${i + 1}`,
        state: states[i % states.length],
        priority: ((i % 3) + 1) as 1 | 2 | 3,
      });
    }
  },

  /** The founder's finished requests: one seen, one not. */
  requests: (d) => {
    // The tasks behind them, so task.seen finds them.
    d.tasks.seed({ id: 5983, from: ME, to: 'handline.pc', title: 'Settings in one place', state: 'done' });
    d.tasks.seed({ id: 8613, from: ME, to: 'handline.ui', title: 'Coffee popover for keep-awake', state: 'done' });
    d.requests.add({ task: 5983, seen: true });
    d.requests.add({ task: 8613, seen: false });
  },

  /** The founder's open tasks for the Tasks page's My requests chip: one blocked on the other. */
  'my-requests': (d) => {
    d.tasks.seed({ id: 7031, from: ME, to: 'handline.pc-shell', title: '[결정] 상태 줄 모양', state: 'doing' });
    d.tasks.seed({
      id: 7121,
      from: ME,
      to: 'handline.pc-shell',
      title: '상태 줄 모양 정하기',
      state: 'doing',
      blockers: [{ task: 7031, reason: '' }],
    });
  },

  /** T1688 waits in line for a turn at ios-build, which the architect uses (T8976). */
  'lease-wait': (d) => d.admin.waitForRun(1688),

  /** The architect is held back for the machine's load: its chat and row say so, and agent.force_start starts it. */
  'agent-held': (d) => {
    const s = d.sessions.get(ARCH)!;
    const since = new Date(Date.now() - 4 * 60_000).toISOString();
    s.fx.view = {
      ...s.fx.view,
      status: {
        state: 'waiting',
        reason: 'load',
        text: 'Waiting: the computer is under heavy memory load right now. It starts by itself when the load drops.',
        until: null,
        since,
        tasks: [],
      },
    };
  },

  /** The architect stalled by the daemon: start_failed (long reason), no_session, trust. */
  'stall-start': (d) => {
    stall({
      d,
      kind: 'start_failed',
      title: "Won't start",
      text: 'Could not start: its machine (MacBook Air) is offline.',
      detail: 'launch on runner macbook-air: dial tcp 10.0.0.12:7420: connect: host is down',
    });
  },
  /** stall-wake whose Wake it is held unanswered: the button's running state stays to be seen. */
  'stall-wake-held': (d) => {
    SEEDS['stall-wake'](d);
    d.knobs.hold('agent.unstall');
  },
  'stall-wake': (d) =>
    stall({
      d,
      kind: 'no_session',
      title: "Woke but didn't start",
      text: "Couldn't start after 3 tries",
      detail: 'terminal %91 exited before claude printed its prompt',
    }),
  'stall-trust': (d) =>
    stall({
      d,
      kind: 'trust',
      title: 'Waiting for folder trust',
      text: 'Claude Code is asking whether to trust the files in /Users/ron/work/app. Only you can answer it, in the terminal.',
    }),

  /** The architect waits on another task (status reason task): its chat shows the blocked-by card with the task as a link. */
  'agent-blocked': (d) => {
    const s = d.sessions.get(ARCH)!;
    const since = new Date(Date.now() - 12 * 60_000).toISOString();
    s.fx.view = {
      ...s.fx.view,
      status: { state: 'waiting', reason: 'task', text: 'blocked by T1684 (human)', until: null, since, tasks: [1684] },
    };
  },

  /** The architect hit the session limit (needs_you kind usage): its chat shows the needs-you card. */
  'agent-usage': (d) => {
    const s = d.sessions.get(ARCH)!;
    const since = new Date(Date.now() - 3 * 60_000).toISOString();
    s.fx.view = { ...s.fx.view, needs_you: { kind: 'usage', since, title: 'Usage limit: choose what to do', text: null, source: 'hook' } };
  },

  ...SWITCH_SEEDS,

  /** The architect drives a phone simulator, its browser open beside it. */
  'screen-view-sim': (d) => {
    const s = d.sessions.get(ARCH)!;
    s.fx.view = {
      ...s.fx.view,
      screens: [
        { source: 'browser', in_use: false, url: 'http://localhost:5173/editor', title: 'Sprite editor' },
        { source: 'sim', in_use: true, platform: 'ios', device: 'iPhone 16', app: 'Harbor' },
      ],
    };
  },

  /** The architect uses its browser, a simulator open beside it: its screen view shows each click and what it types. */
  'screen-view': (d) => {
    const s = d.sessions.get(ARCH)!;
    s.fx.view = {
      ...s.fx.view,
      screens: [
        // A sign-in page that asks for a passkey, which nobody can give it in a watch.
        {
          source: 'browser',
          in_use: true,
          url: 'https://accounts.example.com/signin',
          title: 'Sign in',
          passkey_pending: true,
          can_back: true,
          can_forward: false,
        },
        { source: 'sim', in_use: false, platform: 'ios', device: 'iPhone 16', app: 'Harbor' },
        { source: 'window', in_use: false, app: 'Handline', title: 'Settings' },
      ],
    };
    d.screens.busy = { agent: ARCH, source: 'browser' };
  },

  /** The architect drives a web tab the app on another Mac holds: here it is pictures, with where it runs. */
  'screen-view-away': (d) => {
    const s = d.sessions.get(ARCH)!;
    s.fx.view = {
      ...s.fx.view,
      screens: [
        { source: 'browser', in_use: true, web_tab: 'away', machine: 'studio', url: 'https://example.com/signup', title: 'Sign up' },
      ],
    };
    d.screens.busy = { agent: ARCH, source: 'browser' };
  },

  /** The architect asks the app for a web tab at a sign-up page and drives it: looks, types, clicks. */
  'web-tab': (d) => {
    d.webTabs.demo = ARCH;
    const s = d.sessions.get(ARCH)!;
    s.fx.view = {
      ...s.fx.view,
      screens: [{ source: 'browser', in_use: true, web_tab: 'demo', url: 'https://example.com/signup', title: 'Sign up' }],
    };
    d.webTabs.onTab = (tab) => {
      s.fx.view = { ...s.fx.view, screens: s.fx.view?.screens?.map((x) => ({ ...x, web_tab: tab })) };
      d.script.setState(s, s.state);
    };
  },

  /** Three more accounts whose 5-hour number cannot be read as it stands: read 14 minutes ago, its window ended, no window open. */
  'usage-stale': (d) => {
    const h = (n: number) => new Date(Date.now() + n * 3_600_000).toISOString();
    const week = { used_pct: 40, resets_at: h(90), source: 'measured' };
    d.accounts.add({ name: 'delta', age_s: 14 * 60, five_hour: { used_pct: 23, resets_at: h(3), source: 'measured' }, weekly: week });
    d.accounts.add({ name: 'theta', age_s: 30, five_hour: { used_pct: 96, resets_at: h(-0.2), source: 'measured' }, weekly: week });
    d.accounts.add({ name: 'kappa', age_s: 30, five_hour: null, weekly: week });
  },

  /** The account beta stalled on a billing error: its row shows STALLED and a founder can Wake it. */
  'account-stalled': (d) =>
    void d.accounts.stall('beta', { reason: 'billing_error', detail: 'The turn ended: the organization has a billing problem.' }),
  /** A task the architect is working, with its session's to-do list: 3 of 5 done, on the fourth. */
  'task-todo': (d) => {
    const ago = (min: number) => new Date(Date.now() - min * 60_000).toISOString();
    task(d, 8871, {
      id: 8871,
      from: ME,
      to: ARCH,
      title: 'Tasks page: group by owner',
      body: 'Group the tasks page by owner, newest first in each group.',
      state: 'doing',
      created: ago(40),
      todo: { done: 3, total: 5, current: 'Write the grouping test', updated_at: ago(4) },
    });
  },
  ...TURN_SEEDS,
  ...PROPOSAL_SEEDS,
  ...REQUEST_SEEDS,
  ...STORY_SEEDS,
  ...LINE_SEEDS,
  ...CHAT_SEEDS,
  ...DEVICE_SEEDS,
  ...CLUSTER_SEEDS,
  ...LEARNING_SEEDS,
  ...SCHEDULE_SEEDS,
  /** git missing and its install running: daemon.status carries the run until a test ends it with `endInstall`. */
  'installing-git': (d) => {
    d.admin.missingTools = [{ tool: 'git', fix: 'xcode-select --install' }];
    installTool(d, { tool: 'git' });
  },
  /** git missing after an install that failed: its window is kept, ended. */
  'git-install-failed': (d) => {
    d.admin.missingTools = [{ tool: 'git', fix: 'xcode-select --install' }];
    installTool(d, { tool: 'git' });
    endInstall(d, 'git', { ok: false });
  },
  ...TOWN_SEEDS,
  ...PULL_SEEDS,
};

/** Seeds `all` leaves out, asked for by name: another cluster, and a machine without git. */
export const BY_NAME = [
  'web-tab',
  'second-cluster',
  'empty-board',
  'fresh',
  'no-git',
  'installing-git',
  'git-install-failed',
  'cluster3',
  'machine-hold',
  'account-hold',
  'move',
  'usage-real',
  'screen-view-sim',
  ...SEAT_BY_NAME,
];
export const ALL = Object.keys(SEEDS).filter((n) => !BY_NAME.includes(n));

/** Switches the named seeds on: a comma-separated list, where `all` stands for ALL. An unknown name is an error, not a silent no-op. */
export function applySeeds(d: FakeDaemon, names: string | string[]): string[] {
  const list = (Array.isArray(names) ? names : names.split(',')).map((n) => n.trim()).filter(Boolean);
  const on = [...new Set(list.flatMap((n) => (n === 'all' ? ALL : [n])))];
  for (const n of on) {
    const seed = SEEDS[n];
    if (!seed) throw new Error(`no seed "${n}"; known: ${Object.keys(SEEDS).join(', ')}, all`);
    seed(d);
  }
  return on;
}
