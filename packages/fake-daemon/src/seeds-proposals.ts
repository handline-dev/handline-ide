// Seeds for the proposals.
import { MOVE_ASK_SEEDS } from '#src/seeds-move-ask.ts';
import { PULL_REQUEST_SEEDS } from '#src/seeds-pull-requests.ts';
import type { Proposal } from '@handline/contract';
import type { FakeDaemon } from '#src/daemon.ts';
import { newSession } from '#src/session.ts';
import { keepSecret } from '#src/settingsreg.ts';
import { seedEndedRuns } from '#src/runwindows.ts';

type Seed = (d: FakeDaemon) => void;

const ARCH = 'handline.architect';
const AUD = 'handline.auditor';
const CLIENT = 'handline.client'; // local-ref-ok: a fixture agent name

export const PROPOSAL_SEEDS: Record<string, Seed> = {
  ...MOVE_ASK_SEEDS,
  ...PULL_REQUEST_SEEDS,
  /** Proposals: a new agent (team, model), a setting change old -> new, one to reject, a command to run (one asked on a task), and a sandbox ask. */
  proposals: (d) => {
    const book = d.script.proposals;
    book.raise({
      id: 901,
      kind: 'add',
      agent: 'handline.new-builder',
      title: 'add handline.new-builder',
      diff: 'add agent handline.new-builder\nteam: Builders\nmodel: sonnet', // local-ref-ok: a fixture agent name
      asked: { vendor: 'claude', model: 'sonnet', team: 'Builders' },
      reason: 'The story has nine independent UI tasks and one builder.',
    });
    book.raise({
      id: 902,
      kind: 'settings',
      agent: ARCH,
      title: `settings ${ARCH}`,
      diff: 'model: sonnet -> opus',
      asked: { sets: { model: 'opus' } },
      reason: 'Design reviews need the stronger model.',
    });
    book.raise({
      id: 903,
      kind: 'retire',
      agent: 'handline.term-build',
      title: 'retire handline.term-build',
      diff: 'retire agent handline.term-build',
      reason: 'Its work is merged. Reject this one to keep the agent.',
    });
    book.raise({
      id: 904,
      kind: 'run',
      agent: 'handline.tools',
      title: 'run a setup command',
      diff: 'run: brew install mas && mas install 497799835 && sudo xcodebuild -license accept && sudo xcode-select --switch /Applications/Xcode.app/Contents/Developer && git push origin HEAD:main\ncwd: /Users/me/handline',
      run: {
        command:
          'brew install mas && mas install 497799835 && sudo xcodebuild -license accept && sudo xcode-select --switch /Applications/Xcode.app/Contents/Developer && git push origin HEAD:main',
        cwd: '/Users/me/handline',
        ...{ risks: ['privilege', 'network'], secrets: [] },
      },
      reason: 'The push needs the keychain, which only you can unlock.',
    });
    // A command the architect asked while doing the web UI task: the task's conversation shows it where it was asked.
    book.raise({
      id: 910,
      kind: 'run',
      agent: ARCH,
      title: `run in /work, with its output told to <@${ARCH}>`,
      diff: 'run: gh auth refresh -s workflow && git push origin HEAD:main\ncwd: /work',
      run: { command: 'gh auth refresh -s workflow && git push origin HEAD:main', cwd: '/work', risks: ['network'], secrets: [] },
      reason: 'The push needs the workflow scope, which only your login can grant.',
      requested_by: ARCH,
      task: 1684,
      created: new Date(Date.now() - 3600e3).toISOString(),
    });
    // One still running, its window waiting on a prompt the command printed, as large as the daemon's own windows (200x50).
    const arch = d.script.sessions.get(ARCH);
    if (arch) {
      const lines = ['$ brew install tmux', '==> Fetching dependencies for tmux: libevent, utf8proc', '==> Installing tmux', 'Password:'];
      d.script.shells.set('%run1', {
        ...newSession(arch.fx, new Date().toISOString()),
        handle: '%run1',
        ...{ lines, cols: 200, rows: 50 },
        hasTerminal: true,
        open: false,
      });
      book.raise({
        id: 914,
        kind: 'run',
        agent: ARCH,
        title: `run in /work, with its output told to <@${ARCH}>`,
        diff: 'run: brew install tmux\ncwd: /work',
        run: { command: 'brew install tmux', cwd: '/work', risks: [], secrets: [], state: 'running', terminal: '%run1' },
        requested_by: ARCH,
        task: 1684,
        state: 'approved',
        created: new Date(Date.now() - 60e3).toISOString(),
        settled: new Date().toISOString(),
      });
    }
    seedEndedRuns(d, ARCH);
    book.raise({
      id: 909,
      kind: 'sandbox',
      agent: AUD,
      title: `sandbox ${AUD}`,
      diff: 'reach pypi.org',
      asked: { sets: { kind: 'host', value: 'pypi.org' } },
      reason: 'The audit tests install their Python linters from PyPI.',
    });
    const ws = d.spaces.list()[0].key;
    book.raise({
      id: 913,
      kind: 'rules',
      agent: ws,
      title: `rules <@${ws}>`,
      diff: `land_by: (none) -> <@${ARCH}>\nland_check: (none) -> hl land check`,
      reason: 'One agent lands, and a screen change lands only with your OK.',
      requested_by: ARCH,
    });
  },

  /** Secret asks: client asks for the App Store Connect key (a file) and its two ids for runs only; term-build asks for three of which
   * two are kept already, so its card offers Replace on those; architect asks to add one, move two between modes and delete one. */
  'proposal-secret-asks': (d) => {
    const book = d.script.proposals;
    const runs = (name: string, { file = false } = {}) => ({ name, op: 'add' as const, file, runs_only: true });
    book.raise({
      id: 920,
      kind: 'secret',
      agent: CLIENT,
      title: `secrets for <@${CLIENT}>`,
      diff: 'secrets: ASC_ISSUER_ID, ASC_KEY_ID, ASC_KEY_P8 (file)\nfor runs only',
      secret: { scope: 'agent', names: [runs('ASC_ISSUER_ID'), runs('ASC_KEY_ID'), runs('ASC_KEY_P8', { file: true })] },
      reason: 'The TestFlight upload signs with the App Store Connect API key.',
      requested_by: CLIENT,
    });
    const BUILD = 'handline.term-build'; // local-ref-ok: a fixture agent name
    keepSecret(d.script.sessions, { target: BUILD, name: 'OPENAI_API_KEY', runsOnly: false });
    const names = ['OPENAI_API_KEY', 'RUNWARE_API_KEY', 'SENTRY_DSN'].map((name) => ({
      name,
      op: 'add' as const,
      file: false,
      runs_only: false,
    }));
    book.raise({
      id: 915,
      kind: 'secret',
      agent: BUILD,
      title: `secrets for <@${BUILD}>`,
      diff: 'secrets: OPENAI_API_KEY, RUNWARE_API_KEY, SENTRY_DSN',
      secret: { scope: 'agent', names },
      reason: 'The image tests call both model APIs and report to Sentry.',
      requested_by: BUILD,
    });
    for (const [name, runsOnly] of [
      ['GITHUB_TOKEN', false],
      ['SENTRY_DSN', false],
      ['NPM_TOKEN', true],
    ] as const)
      keepSecret(d.script.sessions, { target: ARCH, name, runsOnly });
    book.raise({
      id: 925,
      kind: 'secret',
      agent: ARCH,
      title: `secrets for <@${ARCH}>`,
      diff: [
        `keep the secrets OPENAI_API_KEY for <@${ARCH}>`,
        `move SENTRY_DSN of <@${ARCH}> to runs only`,
        `move NPM_TOKEN of <@${ARCH}> to its sessions`,
        `delete GITHUB_TOKEN of <@${ARCH}>`,
      ].join('\n'),
      secret: {
        scope: 'agent',
        names: [
          { name: 'OPENAI_API_KEY', op: 'add', file: false, runs_only: false },
          { name: 'SENTRY_DSN', op: 'mode', file: false, runs_only: true, from_runs_only: false },
          { name: 'NPM_TOKEN', op: 'mode', file: false, runs_only: false, from_runs_only: true },
          { name: 'GITHUB_TOKEN', op: 'remove', file: false, runs_only: false },
        ],
      },
      reason: 'Only the release run reports to Sentry, the sessions publish to npm, and the GitHub token is the app login now.',
      requested_by: ARCH,
    });
    for (const name of ['SLACK_TOKEN', 'ASC_KEY_ID']) keepSecret(d.script.sessions, { target: CLIENT, name, runsOnly: false });
    book.raise({
      id: 927,
      kind: 'secret',
      agent: CLIENT,
      title: `secrets for <@${CLIENT}>`,
      diff: [`delete SLACK_TOKEN of <@${CLIENT}>`, `move ASC_KEY_ID of <@${CLIENT}> to runs only`].join('\n'),
      secret: {
        scope: 'agent',
        names: [
          { name: 'SLACK_TOKEN', op: 'remove', file: false, runs_only: false },
          { name: 'ASC_KEY_ID', op: 'mode', file: false, runs_only: true, from_runs_only: false },
        ],
      },
      reason: 'The Slack bot is gone, and only the upload run reads the key id.',
      requested_by: CLIENT,
    });
  },
  /** A context change with its file before and after, and a bundle whose steps each carry their change. */
  'proposal-context': (d) => {
    const book = d.script.proposals;
    const before = '# architect\nDesigns the daemon.\n- Review every plan.';
    const after = '# architect\nDesigns the daemon and the app.\n- Review every plan.\n- Keep briefs short.';
    book.raise({
      id: 918,
      kind: 'context',
      agent: ARCH,
      title: `context ${ARCH}`,
      diff: `replace role of ${ARCH}`,
      changes: [{ kind: 'context', agent: ARCH, file: 'role', diff: `replace role of ${ARCH}`, before, after }],
      reason: 'The role now covers the app too.',
    });
    book.raise({
      id: 919,
      kind: 'bundle',
      agent: '2 changes',
      title: 'bundle 2 changes',
      diff: `set model of ${AUD} to opus\nreplace base of ${AUD}`,
      changes: [
        { kind: 'settings', agent: AUD, diff: `set model of ${AUD} to opus` },
        {
          kind: 'context',
          agent: AUD,
          file: 'base',
          diff: `replace base of ${AUD}`,
          before: 'Audit each land.',
          after: 'Audit each land and each release.',
        },
      ],
    });
  },

  /** One settings change the architect asks of three agents with one why, and a fourth joining it after 8 s: one card, one answer. */
  'proposal-group': (d) => {
    const reason = 'Cost trial for one week: a fresh session at 250k.';
    const ask = (id: number, agent: string, from: number) =>
      d.script.proposals.raise({
        id,
        kind: 'settings',
        agent,
        title: `settings ${agent}`,
        diff: `context_k: ${from} -> 250`,
        asked: { sets: { context_k: '250' } },
        requested_by: ARCH,
        reason,
      });
    ask(921, 'handline.auditor', 700);
    ask(922, 'handline.term-build', 500);
    ask(923, 'handline.tools', 500);
    setTimeout(() => ask(924, 'handline.new-builder', 500), 8000).unref(); // local-ref-ok: a fixture agent name
  },

  /** A schedule the architect asks for, said in words as the daemon writes it. */
  'proposal-schedule': (d) =>
    void d.script.proposals.raise({
      id: 941,
      kind: 'schedule',
      agent: ARCH,
      title: `schedule ${ARCH}`,
      diff: `schedule about every 7 minutes from 09:00 to 17:56: Check the build queue and restart a build that hangs. for ${ARCH}`,
      asked: { sets: { action: 'add', cron: '*/7 9-17 * * *', message: 'Check the build queue and restart a build that hangs.' } },
      requested_by: ARCH,
      reason: 'A hung build waits hours before anyone sees it.',
    }),

  /** Two more proposals: one applying, held for the agent's running turn, and one the founder asked for themself (`requested_by` human). */
  'proposal-held': (d) => {
    const book = d.script.proposals;
    book.raise({
      id: 916,
      kind: 'settings',
      agent: 'handline.auditor',
      title: 'settings handline.auditor',
      diff: 'effort: medium -> high',
      asked: { sets: { effort: 'high' } },
      state: 'applying',
      waiting_on: ['handline.auditor'],
    });
    book.raise({
      id: 905,
      kind: 'retire',
      agent: 'handline.term-build',
      title: 'retire handline.term-build',
      diff: 'retire agent handline.term-build',
      requested_by: 'human',
      reason: 'Held until its running session ends.',
    });
  },

  /** A proposal whose approve did not apply: open again, the daemon's sentence as its error. */
  'proposal-apply-failed': (d) => {
    d.script.proposals.raise({
      id: 908,
      kind: 'settings',
      agent: ARCH,
      title: 'settings handline.architect',
      diff: 'effort: high',
      error:
        'proposal p908 was not applied: agent.yaml is locked by another process. Retry when the lock clears (/Users/x/.handline/agents/handline.architect/agent.yaml).', // local-ref-ok
    });
  },

  /** Bundles the architect asked in its chat: seven retires, one holding work, its apply refused; a mixed one; one allowed, one denied. */
  'proposal-bundles': (d) => {
    const book = d.script.proposals;
    const retire = (agent: string) => ({ kind: 'retire', agent, diff: `retire agent ${agent}` });
    const names = ['bite', 'routine', 'soma', 'kit', 'research', 'clearlogo', 'techstack'];
    const steps = names.map((n) =>
      n === 'kit'
        ? { ...retire(n), preflight: 'Has unmerged work: 2 changed files', worktree: ['save', 'force'] as ('save' | 'force')[] }
        : retire(n),
    );
    const bundle = (id: number, changes: NonNullable<Proposal['changes']>, more = {}) =>
      book.raise({
        id,
        kind: 'bundle',
        agent: `${changes.length} changes`,
        title: `bundle ${changes.length} changes`,
        diff: changes.map((c) => c.diff).join('\n'),
        changes,
        requested_by: ARCH,
        ...more,
      });
    bundle(931, steps, { reason: 'Their projects are folded and none has an open task, memory or lessons. Repos and documents stay.' });
    book.failApply.set(931, 'step 4 of 7 (retire kit) failed: has unmerged work. Nothing was changed: the steps before it were put back.');
    bundle(
      932,
      [
        { kind: 'rules', agent: 'harbor', diff: 'land_by: lander -> harbor/lead' },
        { kind: 'settings', agent: 'harbor', diff: 'session_mode: shared -> own' },
        { kind: 'settings', agent: 'caricat', diff: 'cpu_limit_pct: 75 -> 50' },
        {
          kind: 'context',
          agent: 'harbor',
          file: 'rules',
          diff: 'replace rules of harbor',
          before: 'Land by lander.',
          after: 'Land by harbor/lead.\nKeep briefs short.',
        },
        retire('caricat'),
        retire('issueform'),
      ],
      { reason: 'Harbor merges by its own lead now, and caricat has had no work since its project folded.' },
    );
    bundle(933, steps.slice(0, 3), { state: 'approved', settled: new Date().toISOString() });
    bundle(934, [retire('taro'), { kind: 'settings', agent: 'harbor', diff: 'effort: high -> max' }], {
      state: 'rejected',
      settled: new Date().toISOString(),
    });
  },

  /** Two approved proposals whose change is applied but whose agent did not start: the architect's waits for the load, the auditor's failed. */
  'proposal-followup': (d) => {
    const book = d.script.proposals;
    book.raise({
      id: 906,
      kind: 'settings',
      agent: ARCH,
      title: 'rename handline.architect',
      diff: 'rename handline.architect -> handline.planner',
      state: 'approved',
      settled: new Date().toISOString(),
      follow_up: { agent: ARCH, state: 'waiting', text: 'held: machine load - load 3.09 per core, limit 1.50' },
    });
    book.raise({
      id: 907,
      kind: 'settings',
      agent: AUD,
      title: 'rename handline.auditor',
      diff: 'rename handline.auditor -> handline.reviewer',
      state: 'approved',
      settled: new Date().toISOString(),
      follow_up: { agent: AUD, state: 'failed', text: 'start failed: no free account' },
    });
    // A command run the founder allowed: the daemon's title is the command, which names an agent by its id.
    book.raise({
      id: 917,
      kind: 'run',
      agent: AUD,
      title: `run in /work, with its output told to <@${AUD}>`,
      diff: 'run: git push origin HEAD:main\ncwd: /work',
      reason: `The push needs the keychain, which only you can unlock; <@${AUD}> waits on it.`,
      state: 'approved',
      settled: new Date().toISOString(),
    });
  },

  /** Settings proposals an agent applied by naming the owner's comment: an effort reset and a sandbox entry; and one sandbox ask still open. */
  'proposal-by-comment': (d) => {
    const book = d.script.proposals;
    d.tasks.seed({ id: 9310, from: 'human', to: ARCH, title: 'Speed up the design reviews', state: 'doing' });
    const comment = d.tasks.comment({
      p: { task: 9310, text: 'Put the effort back to the default and let it run pnpm install outside the sandbox.' },
      op: 'add',
      person: 'human',
    });
    book.raise({
      id: 940,
      kind: 'settings',
      agent: ARCH,
      title: `settings ${ARCH}`,
      diff: 'effort: high -> default medium',
      asked: { resets: { effort: 'medium' } },
      reason: 'You asked for it on the task.',
      task: 9310,
      comment,
      state: 'approved',
      settled: new Date().toISOString(),
    });
    book.raise({
      id: 942,
      kind: 'settings',
      agent: ARCH,
      title: `settings ${ARCH}`,
      diff: 'run pnpm install outside the sandbox',
      reason: 'The build installs.',
    });
  },
};
