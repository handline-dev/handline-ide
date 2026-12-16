// A person's Allow or Deny of a proposal, for any screen that draws the buttons.
import { useState } from 'react';
import { classify, isSettled, sentence } from '#src/errors.ts';
import { useProposals } from '#src/read.ts';
import { usePending, useWrite } from '#src/write.ts';

/** How an answer ended. `changed`: the proposal is no longer the one shown. `refused`: the daemon's words for it, if it has any; with
 * `onStep` the apply failed, and the proposal, open again, carries the same words on the step they name. */
export type AnswerEnd = { end: 'taken' } | { end: 'changed' } | { end: 'refused'; said: string | null; onStep: boolean };

/** The answers of proposal `id`. An Allow names the subject proposal.list showed; one the daemon refuses as changed since leaves `changed`
 * set, so a changed proposal is opened and read before it is allowed. `asked` is an answer given anywhere, until the list shows it. */
export function useProposalAnswer(id: number) {
  const decide = useWrite('proposal.decide');
  const listed = useProposals().data?.proposals.find((x) => x.id === id);
  const [changed, setChanged] = useState(false);
  const asked = usePending('proposal.decide').find((w) => w.proposal === id)?.decision;
  /** `worktrees`: the person's answer for each retire step whose worktree holds work. */
  const answer = async (decision: 'approve' | 'reject', worktrees: Record<string, 'save' | 'force'> = {}): Promise<AnswerEnd> => {
    const allow = decision === 'approve';
    try {
      await decide.mutateAsync({
        proposal: id,
        decision,
        ...(allow && listed ? { subject: listed.subject } : {}),
        ...(allow && Object.keys(worktrees).length ? { worktrees } : {}),
      });
      return { end: 'taken' };
    } catch (e) {
      const f = classify(e);
      if (!isSettled(e) && f.kind === 'refused' && f.gate === 'proposal_changed') {
        setChanged(true);
        return { end: 'changed' };
      }
      // Settled elsewhere meanwhile: the proposal shows how it ended, so there is nothing to say.
      return { end: 'refused', said: isSettled(e) ? null : sentence(f), onStep: f.kind === 'refused' && !f.gate };
    }
  };
  return { listed, asked, changed, answer };
}
