// A person's Allow or Deny of a proposal, for any screen that draws the buttons.
import { RpcError, type HangPlace, type Proposal } from '@handline/client';
import { useState } from 'react';
import { classify, isSettled, sentence } from '#src/errors.ts';
import { useData } from '#src/data-context.ts';
import { useProposals } from '#src/read.ts';
import { usePending, useWrite, wasSaid } from '#src/write.ts';

/** How an answer ended. `told`: the store has said the refusal, so the screen does not. `changed`: the proposal is no longer the one shown. `moved`: only the place a thing would hang at is another, and
 * the proposal, open again, has the new one. `refused`: the daemon's words for it, if it has any; with
 * `onStep` the apply failed, and the proposal, open again, carries the same words on the step they name. */
export type AnswerEnd =
  { end: 'taken' } | { end: 'changed' } | { end: 'moved' } | { end: 'refused'; said: string | null; onStep: boolean; told?: boolean };

type Asked = { subject?: string; hang_place?: HangPlace };

/** Whether `e` refused an Allow only because its place is taken: what was asked for is the same. */
function placeTaken({ subject, hang_place }: Asked, e: unknown): boolean {
  if (!hang_place || !(e instanceof RpcError) || e.gate !== 'proposal_changed') return false;
  return (e.data?.proposal as Proposal | undefined)?.subject === subject;
}

type Decision = 'approve' | 'reject';
/** An answer's words by what they answer, until it is taken. */
const notes = new Map<string, string>();

/** Proposal events omit changes until the list is read again. A bundle may hold a prompt change. */
function textMissing(p: Proposal): boolean {
  if (p.kind === 'preferences') return !p.changes?.some((change) => change.kind === 'preferences' && change.diff.trim());
  return (p.kind === 'context' || p.kind === 'bundle') && (!p.changes || p.changes.some((c) => c.kind === 'context' && c.after == null));
}

/** Whether what proposal `p` changes can be read yet; `failed`: the read ended without it, and `retry` asks again. */
export function useProposalText(p: Proposal | undefined): { text: 'read' | 'reading' | 'failed'; retry: () => void } {
  const list = useProposals();
  const missing = p !== undefined && textMissing(p);
  return { text: !missing ? 'read' : list.isFetching ? 'reading' : 'failed', retry: () => void list.refetch() };
}

/** Whether any of these proposals changes something not read yet: they are not to be allowed together until it is. */
export function useAnyUnread(ids: readonly number[]): boolean {
  const list = useProposals().data?.proposals;
  return ids.some((id) => {
    const p = list?.find((x) => x.id === id);
    return !p || textMissing(p);
  });
}

/** The ids of the proposals decided only on their open card: a preferences review is read, not answered from a list. */
export function useCardOnlyIds(): ReadonlySet<number> {
  const list = useProposals().data?.proposals;
  return new Set(list?.filter((x) => x.kind === 'preferences').map((x) => x.id));
}

/** The person's words that went with their answer to `p`, from the press on; none while it waits. */
export function useProposalNote(p: Proposal | undefined): string | undefined {
  const sent = usePending('proposal.decide').find((w) => w.proposal === p?.id)?.note;
  return sent?.trim() || (p?.state === 'open' ? undefined : p?.note); // an apply cut short leaves it open with the note
}

/** The answers of proposal `id`. An Allow names the subject the list showed; one refused as changed since leaves `changed` set until it is
 * opened and read. `inline`: the pane says a refusal itself (from `answer`'s `said`), so the store raises no toast for it. `noPlace` (a thing to hang has no free place) and `unread` (what it changes is not here yet) also hold Allow back.
 * `asked` is an answer given anywhere, until the list shows it. `keptNote` gives the words of a refused answer. */
export function useProposalAnswer(id: number, shownKind?: Proposal['kind'], opts: { inline?: boolean } = {}) {
  const { daemon } = useData();
  const keyOf = (decision: Decision) => `${daemon}:${id}:${decision}`;
  const decide = useWrite('proposal.decide', undefined, opts);
  const listed = useProposals().data?.proposals.find((x) => x.id === id);
  const unread = useProposalText(listed).text !== 'read';
  const reviewUnread = (listed?.kind ?? shownKind) === 'preferences' && (!listed || unread);
  const kindUnknown = !(listed?.kind ?? shownKind); // no answer before the list or the view says what it is
  const [changed, setChanged] = useState(false);
  const asked = usePending('proposal.decide').find((w) => w.proposal === id)?.decision;
  const noPlace = !!listed?.hang?.place_error;
  /** `worktrees`: the person's answer for each retire step whose worktree holds work. `place`: where the screen said a thing will hang.
   * `note`: their words to the agent. `grant`: how long a sandbox ask's entry is allowed. */
  const answer = async (
    decision: Decision,
    {
      worktrees = {},
      place,
      note,
      grant,
    }: { worktrees?: Record<string, 'save' | 'force'>; place?: HangPlace; note?: string; grant?: 'once' | 'always' } = {},
  ): Promise<AnswerEnd> => {
    if (reviewUnread || kindUnknown) return { end: 'refused', said: null, onStep: false };
    if (note !== undefined) notes.set(keyOf(decision), note); // until it is taken: a refusal gives the words back, an emptied box none
    const allow = decision === 'approve';
    const subject = listed?.subject;
    try {
      await decide.mutateAsync({
        proposal: id,
        decision,
        ...(allow && listed ? { subject, ...grantOf(listed) } : {}),
        ...(allow && Object.keys(worktrees).length ? { worktrees } : {}),
        ...(allow && place ? { hang_place: place } : {}),
        ...(allow && grant && { grant }),
        ...(note && { note }),
      });
      notes.delete(keyOf(decision));
      return { end: 'taken' };
    } catch (e) {
      if (placeTaken({ subject, hang_place: place }, e)) return { end: 'moved' };
      const f = classify(e);
      if (!isSettled(e) && f.kind === 'refused' && f.gate === 'proposal_changed') {
        setChanged(true);
        return { end: 'changed' };
      }
      // Settled elsewhere meanwhile: the proposal shows how it ended, so there is nothing to say.
      return { end: 'refused', said: isSettled(e) ? null : sentence(f), onStep: f.kind === 'refused' && !f.gate, told: wasSaid(e) };
    }
  };
  return {
    listed,
    asked,
    changed,
    noPlace,
    unread,
    reviewUnread,
    kindUnknown,
    answer,
    keptNote: (decision: Decision) => notes.get(keyOf(decision)),
  };
}

/** What an Allow of `p` adds so the daemon takes it: a sandbox ask is refused without a grant. Allow alone is the narrow one, once. */
export const grantOf = (p: { sandbox?: unknown } | null | undefined): { grant?: 'once' } => (p?.sandbox ? { grant: 'once' } : {});
