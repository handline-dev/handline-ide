// Seed for an agent's ask to move a workspace.
import type { FakeDaemon } from '#src/daemon.ts';

const ARCH = 'handline.architect'; // local-ref-ok: a fixture agent name

export const MOVE_ASK_SEEDS: Record<string, (d: FakeDaemon) => void> = {
  /** An agent asks to move a workspace to another machine. */
  'move-ask': (d) => {
    d.script.proposals.raise({
      id: 951,
      kind: 'call',
      agent: ARCH,
      title: 'call workspace.move',
      diff: 'workspace.move',
      reason: 'The Mac mini is short on disk, and the MacBook Air is idle.',
      move: {
        workspace: 'harbor',
        from: 'Mac mini',
        to: 'MacBook Air',
        agents: ['architect', 'auditor', 'term-build'],
        folders: 2,
        worktrees: 12,
      },
    });
  },
};
