// Seeds for the Requests view beyond the founder's turn.
import type { Prompt } from '@handline/contract';
import type { FakeDaemon } from '#src/daemon.ts';
import { FOUNDER } from '#src/founder.ts';

type Seed = (d: FakeDaemon) => void;

export const REQUEST_SEEDS: Record<string, Seed> = {
  /** The architect holds a task that waits on two of term-build's: the sidebar's hourglass and its line. */
  'waits-on': (d) => {
    d.tasks.seed({ id: 1684, from: 'human', to: 'handline.architect', title: 'Web UI design', state: 'doing' });
    d.tasks.seed({ id: 1786, from: 'handline.architect', to: 'handline.term-build', title: 'Split the store', state: 'doing' });
    d.tasks.seed({ id: 1787, from: 'handline.architect', to: 'handline.term-build', title: 'Tidy the list', state: 'queued' });
    d.tasks.find(1684).blockers = [
      { task: 1786, reason: 'needs the store' },
      { task: 1787, reason: 'needs the list' },
    ];
  },
  /** A founder's turn that holds a task up, and a draft queued work waits on with no turn on it, which is no row of theirs: its opener's. */
  'held-turn': (d) => {
    const ago = (m: number) => new Date(Date.now() - m * 60_000).toISOString();
    d.tasks.seed({
      id: 3950,
      from: 'handline.architect',
      to: 'handline.term-build',
      title: 'Split the session store',
      state: 'draft',
      status: {
        state: 'waiting',
        reason: 'opener',
        text: 'draft: architect has not queued it',
        until: null,
        since: ago(19 * 60),
        tasks: [],
      },
    });
    d.tasks.seed({
      id: 3951,
      from: 'handline.architect',
      to: 'handline.ui',
      title: 'Show the split sessions',
      state: 'queued',
      blockers: [{ task: 3950, reason: 'needs the split store' }],
    });
    const ask = 'Which goes first: the store or the list?';
    const turns = [
      {
        agent: FOUNDER,
        ask,
        comment: null,
        by: 'handline.architect',
        since: ago(90),
        on_pass: null,
        evidence: null,
        edited: null,
        earlier: [],
      },
    ];
    d.tasks.seed({ id: 3954, from: 'handline.architect', to: 'handline.lander', title: 'Pick the merge order', state: 'queued', turns });
    d.tasks.seed({
      id: 3955,
      from: 'handline.architect',
      to: 'handline.lander',
      title: 'Land the session split',
      state: 'queued',
      blockers: [{ task: 3954, reason: 'needs the merge order' }],
    });
    d.tasks.holds.set(3954, [3955]);
  },

  /** handline.term-build asks again for a command it was allowed before word for word: its card offers Always allow for it. */
  'always-allow': (d) => {
    const s = d.sessions.get('handline.term-build');
    if (!s) return;
    s.prompt = {
      id: 'always-seed',
      agent: 'handline.term-build',
      kind: 'permission',
      tool: 'Bash',
      command: 'pnpm --dir apps/web test',
      reason: null,
      lines: [],
      options: [
        { key: 'yes', label: 'Allow once', answer: 'yes', highlighted: true },
        {
          key: 'always',
          label: 'Always allow term-build Bash(pnpm --dir apps/web test)',
          answer: 'yes',
          rule: 'Bash(pnpm --dir apps/web test)',
        },
        { key: 'no', label: 'Deny', answer: 'no' },
      ],
      since: new Date().toISOString(),
    };
  },

  /** The term-build fixture agent asks to capture Safari (hl screen), which is not always allowed; Finder is. */
  'capture-ask': (d) => {
    const agent = 'handline.term-build'; // local-ref-ok: a fixture agent
    const s = d.sessions.get(agent);
    if (!s) return;
    s.prompt = {
      id: 'capture-seed',
      agent,
      kind: 'permission',
      tool: 'Screen capture',
      command: 'Capture Safari',
      reason: 'Check the sign-in page renders after the fix',
      lines: ['Capture Safari', 'com.apple.Safari', 'Check the sign-in page renders after the fix'],
      options: [
        { key: 'allow', label: 'Allow once', answer: 'yes', highlighted: false },
        { key: 'always', label: 'Always allow Safari, for all agents', answer: 'yes', highlighted: false },
        { key: 'deny', label: "Don't allow", answer: 'no', highlighted: false },
      ],
      since: new Date().toISOString(),
      source: 'capture',
      app: { bundle: 'com.apple.Safari', name: 'Safari' },
    };
    s.fx.view = {
      ...s.fx.view,
      needs_you: { kind: 'permission', since: s.prompt.since, title: 'Waiting for your OK', text: 'Capture Safari', source: 'capture' },
    };
    d.captures.seed({ bundle: 'com.apple.finder', name: 'Finder', kind: 'capture', since: new Date(Date.now() - 86400e3).toISOString() });
  },

  /** The same agent asks to control Safari; Finder is always allowed to capture and TextEdit to control. */
  'control-ask': (d) => {
    REQUEST_SEEDS['capture-ask']?.(d);
    const s = d.sessions.get('handline.term-build'); // local-ref-ok: a fixture agent
    if (!s?.prompt) return;
    s.prompt = {
      ...s.prompt,
      tool: 'Screen control',
      command: 'Control Safari',
      lines: ['Control Safari', 'com.apple.Safari', s.prompt.reason ?? ''],
      options: s.prompt.options.map((o) => (o.key === 'allow' ? { ...o, label: 'Allow until Stop' } : o)),
      grant: 'control',
    };
    d.captures.seed({
      bundle: 'com.apple.TextEdit',
      name: 'TextEdit',
      kind: 'control',
      since: new Date(Date.now() - 2 * 86400e3).toISOString(),
    });
  },

  /** term-build's permission card with a task card drawn right under it in its chat. */
  'card-under-prompt': (d) => {
    REQUEST_SEEDS['control-ask']?.(d);
    d.tasks.seed({ id: 1890, from: 'handline.lander', to: 'handline.term-build', title: 'Recovery on another account', state: 'doing' }); // local-ref-ok: fixture agents
    d.chat.seed('handline.term-build', {
      // local-ref-ok: a fixture agent
      // local-ref-ok: a fixture agent
      // local-ref-ok: fixture agents
      from: 'handline.lander', // local-ref-ok: fixture agents
      to: 'handline.term-build', // local-ref-ok: fixture agents
      kind: 'task',
      tasks: [{ id: 1890, title: 'Recovery on another account' }],
      body: 'Handed to you: Recovery on another account',
      at: new Date().toISOString(),
      landing: 'delivered',
    });
  },

  /** Three agents each stand on a prompt in Requests: a command with its reason, a file read with none, and a question. */
  'prompt-asks': (d) => {
    const since = new Date(Date.now() - 4 * 60_000).toISOString();
    const yesNo = [
      { key: 'yes', label: 'Yes', answer: 'yes' as const, highlighted: true },
      { key: 'no', label: 'No', answer: 'no' as const },
    ];
    const asks: Prompt[] = [
      {
        id: 'ask-reason',
        agent: 'handline.term-build', // local-ref-ok: a fixture agent
        kind: 'permission',
        tool: 'Bash',
        command: 'cp /private/tmp/fresh-eyes/answer.md .tasks/review/answer.md',
        reason: 'Copy fresh-eyes output into the task folder',
        lines: [],
        options: yesNo,
        since,
      },
      {
        id: 'ask-plain',
        agent: 'handline.auditor', // local-ref-ok: a fixture agent
        kind: 'permission',
        tool: 'Read',
        command: '/srv/site/docs/release-notes.md',
        reason: null,
        lines: [],
        options: yesNo,
        since,
      },
      {
        id: 'ask-question',
        agent: 'handline.architect', // local-ref-ok: a fixture agent
        kind: 'question',
        lines: ['Which list goes first on the page?', '1. Gaps', '2. Plan'],
        options: [
          { key: '1', label: 'Gaps' },
          { key: '2', label: 'Plan' },
        ],
        since,
      },
    ];
    for (const p of asks) {
      const s = d.sessions.get(p.agent);
      if (s) s.prompt = p;
      d.inbox.add({ kind: 'prompt', agent: p.agent, title: p.command ?? p.lines[0] ?? '', prompt: p, created: since });
    }
  },

  /** prompt-asks, where the permission ask was answered on an iPhone before this app heard: Allow or Deny says so as a result. */
  'prompt-settled': (d) => {
    REQUEST_SEEDS['prompt-asks']?.(d);
    const labels: Record<string, string> = { 'handline.term-build': 'Allowed', 'handline.architect': 'Answered' }; // local-ref-ok: fixture agents
    for (const [agent, answer_label] of Object.entries(labels)) {
      const s = d.sessions.get(agent);
      if (s?.prompt) s.ended = { ...s.ended, [s.prompt.id]: { answer_label, answer_by: 'Alex on iPhone' } };
    }
  },

  /** Two prompts past their hour, which only their agents' terminals can answer: one with a command, one of another tool with only lines. */
  'prompt-past-hour': (d) => {
    const since = new Date(Date.now() - 2 * 3600e3).toISOString();
    const [BUILD, AUD] = ['handline.term-build', 'handline.auditor']; // local-ref-ok
    const build = d.sessions.get(BUILD);
    if (build)
      build.prompt = {
        id: 'past-hour-cmd',
        agent: BUILD,
        kind: 'permission',
        tool: 'Bash',
        command: 'sudo xcodebuild -runFirstLaunch',
        reason: 'Installs the simulator runtimes the tests need.',
        lines: ['Use Bash: sudo xcodebuild -runFirstLaunch', 'Installs the simulator runtimes the tests need.'],
        options: [],
        since,
      };
    const aud = d.sessions.get(AUD);
    if (aud)
      aud.prompt = {
        id: 'past-hour-lines',
        agent: AUD,
        kind: 'permission',
        tool: 'WebFetch',
        command: null,
        reason: null,
        lines: ['Fetch https://example.com/release-notes', 'Reads the release notes to check the version.'],
        options: [],
        since,
      };
  },

  /** Three comments to the founder that ask nothing, on the founder's own tasks, one seen in its author's chat: Requests lists the other two as notes. */
  'founder-notes': (d) => {
    const titles = [
      'Story 4: several machines working as one',
      'Story 6: worker pool across accounts',
      'Story 9: the app tells me what to look at',
    ];
    titles.forEach((title, i) => {
      const at = new Date(Date.now() - (60 + i) * 60_000).toISOString();
      const author = i ? 'handline.ui' : 'handline.lander';
      const comments = [{ id: 5000 + i, task: 3890 + i, author, at, text: '<@human> Landed on main.' }];
      d.tasks.seed({ id: 3890 + i, from: 'human', to: 'human', title, state: 'queued', comments });
    });
    // The founder read the lander's chat after its note: that note is read; handline.ui's two are not.
    const seen = d.chat.seed('handline.lander', {
      from: 'handline.lander',
      to: 'human',
      body: 'T3890 is on main.',
      at: new Date(Date.now() - 30 * 60_000).toISOString(),
      landing: 'delivered',
    });
    d.chat.seen({ agent: 'handline.lander', up_to: seen });
  },
};
