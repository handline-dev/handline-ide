// The team a lead proposes after reading the chats a person carried on from (groupSameChange folds its add proposals): one row per
// member with a box to leave it out, Not now, and Create team N, whose press is the OK. While the lead still reads, the same card loads.
import { useNameOf, usePending, useWrite } from '@handline/app-data';
import { useStore } from '@handline/app-react';
import type { Proposal } from '@handline/client';
import { Users } from 'lucide-react';
import { useLost } from '#src/connection/lost.ts';
import { vendorOf } from '#src/onboarding/vendors.tsx';
import { Button } from '#src/ui/Button.tsx';
import { Mark } from '#src/ui/Face.tsx';
import { CARD_BLOCK } from '#src/chat/cardBlock.ts';
import { Spinner } from '#src/ui/Loading.tsx';
import { sayFailedRows } from '#src/ui/sayFailedRows.ts';

function Frame({ count, children }: { count?: number; children: React.ReactNode }) {
  return (
    <div className={`${CARD_BLOCK} flex flex-col rounded-lg border border-border text-sm`}>
      <div className="flex items-center gap-2 px-3 py-2.5 font-medium text-fg">
        <Users size={16} />
        New team
        {!!count && <span className="font-normal text-muted">· {count}</span>}
      </div>
      {children}
    </div>
  );
}

/** The card while the lead reads what was carried. */
export function NewTeamLoading() {
  return (
    <Frame>
      <div role="status" className="flex items-center gap-2 border-t border-border px-3 py-3 text-muted">
        <Spinner size={16} />
        Reading the repo and the chat…
      </div>
    </Frame>
  );
}

export function NewTeamCard({ group: all, left, toggle }: { group: Proposal[]; left: Set<number>; toggle: (id: number) => void }) {
  // Members already answered stay out: a second press must not decide them again.
  const group = all.filter((p) => p.state === 'open');
  const nameOf = useNameOf();
  const decide = useWrite('proposal.decide', undefined, { inline: true });
  const store = useStore();
  const lost = useLost();
  const busy = usePending('proposal.decide').some((w) => group.some((p) => p.id === w.proposal));
  const picked = group.filter((p) => !left.has(p.id));
  // All at once, so each is out from the press.
  const send = (approve: boolean, rows: Proposal[]) => {
    const failed: { p: Proposal; why: unknown }[] = [];
    const asked = rows.map((p) =>
      decide
        .mutateAsync(approve ? { proposal: p.id, decision: 'approve', subject: p.subject } : { proposal: p.id, decision: 'reject' })
        .catch((why: unknown) => {
          failed.push({ p, why });
        }),
    );
    void Promise.all(asked).then(() =>
      sayFailedRows(store, 'proposal.decide', {
        failed,
        again: (x) =>
          send(
            approve,
            x.map((f) => f.p),
          ),
        line: ([first, ...more]) =>
          more.length ? `Couldn't answer ${more.length + 1} of ${rows.length}` : `Couldn't answer ${nameOf(first.p.agent)}: try again`,
      }),
    );
  };
  const answer = (approve: boolean) => send(approve, approve ? picked : group);
  return (
    <Frame count={group.length}>
      {group.map((p) => {
        const off = left.has(p.id);
        const job = p.changes?.find((c) => c.kind === 'add')?.job;
        return (
          <label key={p.id} className={`flex min-h-12 items-center gap-3 border-t border-border px-3 py-2 ${off ? 'text-muted' : ''}`}>
            <input type="checkbox" checked={!off} onChange={() => toggle(p.id)} aria-label={nameOf(p.agent)} />
            <Mark who={p.agent} />
            <span className={`w-28 shrink-0 truncate font-medium ${off ? '' : 'text-fg'}`}>{nameOf(p.agent)}</span>
            <span className="min-w-0 flex-1 truncate">{job}</span>
            {p.asked?.vendor && (
              <span className="shrink-0 rounded-md border border-border px-2 py-0.5 text-xs text-muted">
                {vendorOf(p.asked.vendor).name}
              </span>
            )}
          </label>
        );
      })}
      <div className="flex justify-end gap-2 border-t border-border px-3 py-2.5 max-sm:*:flex-1">
        <Button busy={busy} disabled={lost} onClick={() => answer(false)}>
          Not now
        </Button>
        <Button variant="primary" icon={<Users />} busy={busy} disabled={lost || !picked.length} onClick={() => answer(true)}>
          Create team {picked.length}
        </Button>
      </div>
    </Frame>
  );
}
