// The macOS permission windows an agent's command raised, in each state the app draws: several from one command on another Mac with
// one up and the command over, one on this Mac while its command runs, one whose process leads to no agent, and the lines an answered
// window leaves in the agent's chat (allowed, denied, answered).
import type { MacAsk } from '@handline/contract';
import type { FakeDaemon } from '#src/daemon.ts';
import { AGENTS } from '#src/fixtures.ts';
import { RUNNER_NODE, SELF_NODE } from '#src/usage.ts';

const [BUILD, ARCHITECT] = [AGENTS[0].name, AGENTS[1].name];

const ago = (min: number) => new Date(Date.now() - min * 60_000).toISOString();

const FOUR: MacAsk = {
  id: '1',
  node: RUNNER_NODE,
  machine: 'Studio',
  agent: ARCHITECT,
  task: 1684,
  command: 'find ~ -name "*.pen" -newer docs/design -maxdepth 3',
  since: ago(42),
  ended: true,
  asks: [
    { name: 'Desktop folder', state: 'waiting', at: ago(42) },
    { name: 'Documents folder', state: 'waiting', at: ago(42) },
    { name: 'Downloads folder', state: 'denied', at: ago(30) },
    { name: 'Pictures folder', state: 'allowed', at: ago(28) },
  ],
};

const HERE: MacAsk = {
  id: '2',
  node: SELF_NODE,
  machine: 'mac',
  agent: BUILD,
  task: null,
  command: 'screencapture -x /tmp/shot.png',
  since: ago(1),
  ended: false,
  asks: [{ name: 'Screen Recording', state: 'waiting', at: ago(1) }],
};

const NO_AGENT: MacAsk = {
  id: '3',
  node: SELF_NODE,
  machine: 'mac',
  agent: null,
  task: null,
  command: 'ffmpeg -f avfoundation -i 0 -frames:v 1 cam.png',
  since: ago(5),
  ended: false,
  asks: [{ name: 'Camera', state: 'waiting', at: ago(5) }],
};

/** What a row asks for while it is up: the names of its windows that wait. */
const title = (m: MacAsk) =>
  m.asks
    .filter((a) => a.state === 'waiting')
    .map((a) => a.name)
    .join(', ');

/** Its row in the alerts, as the daemon's for a macos item. */
function row(d: FakeDaemon, m: MacAsk) {
  d.tasks.warnings.push({
    task: m.task,
    title: title(m),
    kind: 'warning',
    source: 'macos',
    id: m.id,
    agent: m.agent,
    ask: null,
    warning: null,
    items: [],
    unread: 0,
    first_unread: null,
    last_at: m.since,
    macos: m,
  });
}

export const MACOS_SEEDS: Record<string, (d: FakeDaemon) => void> = {
  macos: (d) => {
    for (const m of [FOUR, HERE, NO_AGENT]) {
      row(d, m);
      if (m.agent) d.sessions.get(m.agent)!.macosAsk = m;
    }
    for (const [name, state, min] of [
      ['Desktop folder', 'denied', 50],
      ['Downloads folder', 'allowed', 48],
      ['Camera', 'answered', 46],
    ] as const)
      d.chat.seedItem(ARCHITECT, { at: ago(min), kind: 'macos_answered', macos_answered: { name, state } });
    d.emit('for_you', 'for_you.opened', {
      title: 'macOS asks for Desktop folder, Documents folder on Studio',
      data: {
        item: {
          kind: 'macos',
          id: FOUR.id,
          task: FOUR.task,
          agent: ARCHITECT,
          need: 'alert',
          title: title(FOUR),
          since: FOUR.since,
          macos: FOUR,
        },
        count: d.tasks.pending().filter((r) => r.kind !== 'warning').length,
        notice: {
          id: 'macos:1',
          kind: 'allow',
          title: 'architect · T1684', // local-ref-ok, a fake task
          body: 'macOS asks for Desktop folder, Documents folder on Studio',
          silent: false,
        },
      },
    });
  },
};
