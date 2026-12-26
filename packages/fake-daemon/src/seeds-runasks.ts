// Seeds for run proposals asked on a task, each that task's one ask.
import type { FakeDaemon } from '#src/daemon.ts';
import { FOUNDER } from '#src/founder.ts';
import { runEvidence } from '#src/runwindows.ts';

type Seed = (d: FakeDaemon) => void;

const ARCH = 'handline.architect'; // local-ref-ok: a fixture agent name
const AUD = 'handline.auditor'; // local-ref-ok: a fixture agent name
const CLIENT = 'handline.client'; // local-ref-ok: a fixture agent name

export const RUN_ASK_SEEDS: Record<string, Seed> = {
  /** A command the architect asked to run, allowed, that failed: its line in the architect's chat. */
  'run-failed': (d) => {
    d.script.proposals.raise({
      id: 970,
      kind: 'run',
      agent: ARCH,
      title: `run in /work, with its output told to <@${ARCH}>`,
      diff: 'run: pnpm build\ncwd: /work',
      run: {
        command: 'pnpm build',
        cwd: '/work',
        risks: [],
        secrets: [],
        state: 'failed',
        exit: 1,
        output: '$ pnpm build\nsrc/app.ts:42 type error: string is not assignable to number',
      },
      requested_by: ARCH,
      state: 'approved',
      created: new Date(Date.now() - 600e3).toISOString(),
      settled: new Date(Date.now() - 540e3).toISOString(),
    });
  },

  /** A run proposal is its task's one ask: one task waits on the founder's Allow of a run, one's run runs (listed, in no count), and one
   * holds a run and another agent's question, two asks on one row. */
  'run-asks': (d) => {
    const book = d.script.proposals;
    const ago = (min: number) => new Date(Date.now() - min * 60_000).toISOString();
    const run = (command: string) => ({ command, cwd: '/work', risks: ['network'], secrets: ['ASC_KEY_P8'] });
    const asks = ({ id, title, pid, min }: { id: number; title: string; pid: number; min: number }) =>
      d.tasks.seed({
        id,
        from: ARCH,
        to: CLIENT,
        title,
        state: 'doing',
        created: ago(90),
        turns: [
          {
            agent: FOUNDER,
            ask: `Run proposal ${runEvidence(pid)}`,
            by: CLIENT,
            since: ago(min),
            on_pass: 'run',
            evidence: runEvidence(pid),
            edited: null,
            earlier: [],
          },
        ],
        acting: FOUNDER,
      } as never);
    asks({ id: 9401, title: 'iOS build for TestFlight', pid: 960, min: 6 });
    book.raise({
      id: 960,
      kind: 'run',
      agent: CLIENT,
      title: `run in /work, with its output told to <@${CLIENT}>`,
      diff: 'run: tools/testflight.sh\ncwd: /work',
      run: run('tools/testflight.sh'),
      reason: 'The upload needs the App Store Connect key, which only you can allow.',
      requested_by: CLIENT,
      task: 9401,
      created: ago(6),
    });
    d.tasks.seed({ id: 9402, from: ARCH, to: CLIENT, title: 'Android build for the store', state: 'doing', created: ago(80) });
    book.raise({
      id: 961,
      kind: 'run',
      agent: CLIENT,
      title: `run in /work, with its output told to <@${CLIENT}>`,
      diff: 'run: tools/playstore.sh\ncwd: /work',
      run: { ...run('tools/playstore.sh'), state: 'running', terminal: '%run2', started: ago(3) },
      requested_by: CLIENT,
      task: 9402,
      state: 'approved',
      created: ago(5),
      settled: ago(3),
    });
    asks({ id: 9403, title: 'Register the paired iPhone for testing', pid: 962, min: 4 });
    d.inbox.add({
      kind: 'ask',
      agent: AUD,
      title: 'Register the paired iPhone as a test device?',
      body: 'Register the paired iPhone as a test device?',
      task: 9403,
    });
    book.raise({
      id: 962,
      kind: 'run',
      agent: CLIENT,
      title: `run in /work, with its output told to <@${CLIENT}>`,
      diff: 'run: tools/devices.sh add\ncwd: /work',
      run: run('tools/devices.sh add'),
      reason: 'Adding a device needs the App Store Connect key.',
      requested_by: CLIENT,
      task: 9403,
      created: ago(4),
    });
  },
};
