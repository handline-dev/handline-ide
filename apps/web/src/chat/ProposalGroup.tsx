// One settings change asked of several agents (groupSameChange): a row per agent with its old and new value, a box to leave it out,
// and one Deny all and one Allow for the boxes still ticked.
import { changeRows } from '@handline/app-core/requests';
import { grantOf, sentence, classify, useNameOf, usePending, useWrite } from '@handline/app-data';
import { useStore } from '@handline/app-react';
import type { Proposal } from '@handline/client';
import { ArrowRight, Check } from 'lucide-react';
import { useState } from 'react';
import { useLost } from '#src/connection/lost.ts';
import { Button } from '#src/ui/Button.tsx';
import { GrowList } from '#src/ui/Grow.tsx';
import { countOne, newTally, toastSettledSummary } from '#src/ui/settledSummary.ts';
import { sayFailedRows } from '#src/ui/sayFailedRows.ts';

export function GroupRows({ group, left, toggle }: { group: Proposal[]; left: Set<number>; toggle: (id: number) => void }) {
  const nameOf = useNameOf();
  return (
    <div className="flex flex-col divide-y divide-border rounded-md border border-border">
      <GrowList>
        {group.map((p) => (
          <label key={p.id} className={`flex min-h-0 flex-wrap items-center gap-2 px-3 py-2 ${left.has(p.id) ? 'text-muted' : ''}`}>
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
        ))}
      </GrowList>
    </div>
  );
}

/** Deny all, or Allow each ticked one with the subject it was listed with; one the daemon refuses is said in a toast. */
export function GroupAnswers({ group, left }: { group: Proposal[]; left: Set<number> }) {
  const decide = useWrite('proposal.decide', undefined, { inline: true });
  const store = useStore();
  const nameOf = useNameOf();
  const busy = usePending('proposal.decide').some((w) => group.some((p) => p.id === w.proposal));
  const lost = useLost();
  const picked = group.filter((p) => !left.has(p.id));
  // All at once, so each is out from the press.
  const send = (approve: boolean, rows: Proposal[]) => {
    const tally = newTally();
    const failed: { p: Proposal; why: unknown }[] = [];
    const asked = rows.map((p) =>
      countOne(tally, () =>
        decide.mutateAsync(
          approve ? { proposal: p.id, decision: 'approve', subject: p.subject, ...grantOf(p) } : { proposal: p.id, decision: 'reject' },
        ),
      ).catch((why: unknown) => {
        failed.push({ p, why });
      }),
    );
    void Promise.all(asked).then(() => {
      toastSettledSummary(tally, approve ? 'allowed' : 'denied');
      sayFailedRows(store, 'proposal.decide', {
        failed,
        again: (x) =>
          send(
            approve,
            x.map((f) => f.p),
          ),
        line: ([first, ...more]) =>
          more.length
            ? `Couldn't answer ${more.length + 1} of ${rows.length}`
            : `Couldn't answer ${nameOf(first.p.agent)}: ${sentence(classify(first.why)) || 'try again'}`,
      });
    });
  };
  const answer = (approve: boolean) => send(approve, approve ? picked : group);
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
