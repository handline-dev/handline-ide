// A person's Allow or Deny of a proposal, for any screen that draws the buttons.
import { RpcError, type HangPlace, type Proposal } from '@handline/client';
import { useState } from 'react';
import { classify, isSettled, sentence } from '#src/errors.ts';
import { useProposals } from '#src/read.ts';
import { usePending, useWrite } from '#src/write.ts';

/** How an answer ended. `changed`: the proposal is no longer the one shown. `moved`: only the place a thing would hang at is another, and
 * the proposal, open again, has the new one. `refused`: the daemon's words for it, if it has any; with
 * `onStep` the apply failed, and the proposal, open again, carries the same words on the step they name. */
export type AnswerEnd = { end: 'taken' } | { end: 'changed' } | { end: 'moved' } | { end: 'refused'; said: string | null; onStep: boolean };

type Asked = { subject?: string; hang_place?: HangPlace };

/** Whether `e` refused an Allow only because its place is taken: what was asked for is the same. */
function placeTaken({ subject, hang_place }: Asked, e: unknown): boolean {
  if (!hang_place || !(e instanceof RpcError) || e.gate !== 'proposal_changed') return false;
  return (e.data?.proposal as Proposal | undefined)?.subject === subject;
}

/** The answers of proposal `id`. An Allow names the subject proposal.list showed; one the daemon refuses as changed since leaves `changed`
 * set, so a changed proposal is opened and read before it is allowed. `asked` is an answer given anywhere, until the list shows it.
 * `noPlace`: a thing to hang has no free place now, so it cannot be allowed. */
export function useProposalAnswer(id: number) {
  const decide = useWrite('proposal.decide');
  const listed = useProposals().data?.proposals.find((x) => x.id === id);
  const [changed, setChanged] = useState(false);
  const asked = usePending('proposal.decide').find((w) => w.proposal === id)?.decision;
  const noPlace = !!listed?.hang?.place_error;
  /** `worktrees`: the person's answer for each retire step whose worktree holds work. `place`: where the screen said a thing will hang. */
  const answer = async (
    decision: 'approve' | 'reject',
    { worktrees = {}, place }: { worktrees?: Record<string, 'save' | 'force'>; place?: HangPlace } = {},
  ): Promise<AnswerEnd> => {
    const allow = decision === 'approve';
    const subject = listed?.subject;
    try {
      await decide.mutateAsync({
        proposal: id,
        decision,
        ...(allow && listed ? { subject } : {}),
        ...(allow && Object.keys(worktrees).length ? { worktrees } : {}),
        ...(allow && place ? { hang_place: place } : {}),
      });
      return { end: 'taken' };
    } catch (e) {
      if (placeTaken({ subject, hang_place: place }, e)) return { end: 'moved' };
      const f = classify(e);
      if (!isSettled(e) && f.kind === 'refused' && f.gate === 'proposal_changed') {
        setChanged(true);
        return { end: 'changed' };
      }
      // Settled elsewhere meanwhile: the proposal shows how it ended, so there is nothing to say.
      return { end: 'refused', said: isSettled(e) ? null : sentence(f), onStep: f.kind === 'refused' && !f.gate };
    }
  };
  return { listed, asked, changed, noPlace, answer };
}
