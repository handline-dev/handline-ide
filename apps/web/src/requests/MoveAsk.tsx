// An agent's ask to move a workspace, drawn as what the move does: where it goes, who pauses, what is sent, what is asked after.
import type { Proposal } from '@handline/client';
import { ArrowRight, KeyRound, Pause, Send, type LucideIcon } from 'lucide-react';
import type { ReactNode } from 'react';

type Move = NonNullable<Proposal['move']>;

const count = (n: number, one: string, many: string) => `${n} ${n === 1 ? one : many}`;

export function MoveAsk({ move }: { move: Move }) {
  const { agents } = move;
  return (
    <div className="flex flex-col divide-y divide-border">
      <Line
        icon={ArrowRight}
        label="Moves"
        sub={`${move.workspace} · ${count(move.folders, 'folder', 'folders')} · ${count(move.worktrees, 'worktree', 'worktrees')}`}
      >
        {move.from} → {move.to}
      </Line>
      <Line icon={Pause} label="Meanwhile" sub={agents.join(', ') || undefined}>
        {agents.length ? `${count(agents.length, 'agent pauses', 'agents pause')} until the move ends` : 'No agent pauses'}
      </Line>
      <Line icon={Send} label="Sends" sub="The rest comes from GitHub. Nothing is pushed there." /* copy-ok: the agreed words */>
        {'Only local changes: unpushed commits and uncommitted files' /* copy-ok: the agreed words */}
      </Line>
      <Line icon={KeyRound} label="Logins">
        {`Asked on ${move.to} when an agent starts there, if missing` /* copy-ok: the agreed words */}
      </Line>
    </div>
  );
}

function Line({ icon: Icon, label, sub, children }: { icon: LucideIcon; label: string; sub?: string; children: ReactNode }) {
  return (
    <div className="flex items-start gap-3 py-2.5">
      <Icon size={14} className="mt-1 shrink-0 text-muted" aria-hidden />
      <span className="w-20 shrink-0 text-muted">{label}</span>
      <div className="flex min-w-0 flex-1 flex-col gap-0.5">
        <span className="text-fg">{children}</span>
        {sub && <span className="text-xs text-muted">{sub}</span>}
      </div>
    </div>
  );
}
