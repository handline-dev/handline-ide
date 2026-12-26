// One settings change asked of several agents (groupSameChange): a row per agent with its old and new value, a box to leave it out,
// and one Deny all and one Allow for the boxes still ticked.
import { changeRows } from '@handline/app-core/requests';
import { grantOf, sentence, classify, useNameOf, usePending, useWrite } from '@handline/app-data';
import type { Proposal } from '@handline/client';
import { ArrowRight, Check } from 'lucide-react';
import { useState } from 'react';
import { useLost } from '#src/connection/lost.ts';
import { Button } from '#src/ui/Button.tsx';
import { countOne, newTally, toastSettledSummary } from '#src/ui/settledSummary.ts';
import { toast } from '#src/ui/toast.tsx';

export function GroupRows({ group, left, toggle }: { group: Proposal[]; left: Set<number>; toggle: (id: number) => void }) {
  const nameOf = useNameOf();
  // Rows there when the card first draws just show; only a row joining later opens in.
  const [shown] = useState(() => new Set(group.map((p) => p.id)));
  return (
    <div className="flex flex-col rounded-md border border-border">
      {group.map((p, i) => (
        <div key={p.id} className={`${shown.has(p.id) ? '' : 'grow-in'} ${i ? 'border-t border-border' : ''}`}>
          <label className={`flex min-h-0 flex-wrap items-center gap-2 px-3 py-2 ${left.has(p.id) ? 'text-muted' : ''}`}>
            <input type="checkbox" checked={!left.has(p.id)} onChange={() => toggle(p.id)} />
            <span className={`w-40 shrink-0 truncate ${left.has(p.id) ? '' : 'text-fg'}`}>{nameOf(p.agent)}</span>
            {changeRows(p.diff, p.kind).map((r, k) =>
              'text' in r ? (
                <span key={k}>{r.text}</span>
              ) : (
                <span key={k} className="flex items-center gap-2">
                  <span className="text-muted">{r.what}</span>
                  {r.from && <span className="text-muted line-through">{r.from}</span>}
                  <ArrowRight size={14} className="text-muted" />
                  <span className={left.has(p.id) ? '' : 'font-medium text-fg'}>{r.to}</span>
                </span>
              ),
            )}
          </label>
        </div>
      ))}
    </div>
  );
}

/** Deny all, or Allow each ticked one with the subject it was listed with; one the daemon refuses is said in a toast. */
export function GroupAnswers({ group, left }: { group: Proposal[]; left: Set<number> }) {
  const decide = useWrite('proposal.decide');
  const nameOf = useNameOf();
  const busy = usePending('proposal.decide').some((w) => group.some((p) => p.id === w.proposal));
  const lost = useLost();
  const picked = group.filter((p) => !left.has(p.id));
  // All at once, so each is out from the press.
  const answer = (approve: boolean) => {
    const tally = newTally();
    const asked = (approve ? picked : group).map((p) =>
      countOne(tally, () =>
        decide.mutateAsync(
          approve ? { proposal: p.id, decision: 'approve', subject: p.subject, ...grantOf(p) } : { proposal: p.id, decision: 'reject' },
        ),
      ).catch((e: unknown) => {
        toast(`Couldn't answer ${nameOf(p.agent)}: ${sentence(classify(e)) || 'try again'}`, { tone: 'warning' });
      }),
    );
    void Promise.all(asked).then(() => toastSettledSummary(tally, approve ? 'allowed' : 'denied'));
  };
  return (
    <>
      <Button busy={busy} disabled={lost} onClick={() => answer(false)}>
        Deny all
      </Button>
      <Button icon={<Check />} busy={busy} disabled={lost || !picked.length} onClick={() => answer(true)}>
        Allow {picked.length}
      </Button>
    </>
  );
}

export function useLeftOut() {
  const [left, setLeft] = useState<Set<number>>(() => new Set());
  const toggle = (id: number) =>
    setLeft((s) => {
      const n = new Set(s);
      if (!n.delete(id)) n.add(id);
      return n;
    });
  return { left, toggle };
}
