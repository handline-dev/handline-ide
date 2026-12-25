// Seed for settings proposals an agent applied by naming the owner's comment.
import type { FakeDaemon } from '#src/daemon.ts';

const ARCH = 'handline.architect'; // local-ref-ok: a fixture agent name

export const COMMENT_PROPOSAL_SEEDS: Record<string, (d: FakeDaemon) => void> = {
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
      sandbox: { kind: 'command', value: 'pnpm install' },
      requested_by: ARCH,
      reason: 'The build installs.',
    });
  },
};
