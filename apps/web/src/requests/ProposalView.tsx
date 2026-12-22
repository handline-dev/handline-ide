// An HR proposal read whole: what it does, who asked and why, each change, and Allow or Deny while it waits on the founder.
import { Refs } from '#src/ui/refs.tsx';
import { useDraft, usePending, useProposalNote, useProposals, useProposalWords, useRequests } from '@handline/app-data';
import { NoteBox } from '#src/requests/NoteBox.tsx';
import { Button } from '#src/ui/Button.tsx';
import { ProposalAnswers } from '#src/requests/TurnQuick.tsx';
import { ProposalSteps, useWorktreeAnswers, worktreesOf } from '#src/requests/ProposalSteps.tsx';
import { agoOrDate, runOutcome, type RunOutcome } from '@handline/app-core/shared';
import { Check, Minus, Play, X, type LucideIcon } from 'lucide-react';
import { Ended } from '#src/ui/Ended.tsx';
import { LinesLoading } from '#src/ui/Loading.tsx';
import { Name } from '#src/ui/Face.tsx';
import { SecretTags } from '#src/requests/SecretTags.tsx';
import { ByComment, byComment } from '#src/requests/ByComment.tsx';

const END_ICON: Partial<Record<RunOutcome['mark'], LucideIcon>> = { ok: Check, running: Check, denied: X };

export function ProposalView({ id }: { id: number }) {
  const words = useProposalWords();
  const list = useProposals();
  const answers = useWorktreeAnswers();
  const p = list.data?.proposals.find((x) => x.id === id);
  // The answer buttons are the row's own, from the founder's turn for this proposal; once answered, a run says how it stands in its card instead.
  const turn = useRequests().turn.find((x) => x.source === 'proposal' && x.id === String(id));
  const [draft, setDraft] = useDraft(`proposal:${id}`);
  const answering = usePending('proposal.decide').some((w) => w.proposal === id);
  const note = useProposalNote(p);
  const end = p && p.kind !== 'run' ? runOutcome(p) : null;
  if (!list.data)
    return (
      <div className="mx-auto w-full max-w-3xl px-6 py-5">
        <LinesLoading lines={3} label="Reading the request" />
      </div>
    );
  if (!p) return <p className="m-auto text-sm text-muted">Proposal not found</p>;
  const asks = turn && p.state === 'open';
  return (
    <div className="flex h-full flex-col">
      <div className="min-h-0 flex-1 overflow-auto">
        <div className="mx-auto flex max-w-3xl flex-col gap-5 px-6 py-5 text-sm">
          <div className="flex items-start gap-3">
            <div className="min-w-0 flex-1">
              <h1 className="flex flex-wrap items-center gap-2 text-lg font-semibold text-fg">
                {words.title(p)}
                {p.state === 'open' && <SecretTags p={p} />}
              </h1>
              <p className="text-xs text-muted">
                {p.requested_by && (
                  <>
                    Asked by <Name who={p.requested_by} /> ·{' '}
                  </>
                )}
                {agoOrDate(p.created)}
              </p>
            </div>
            {byComment(p) ? (
              <span className="flex min-h-7 max-w-1/2 items-center text-xs">
                <ByComment p={p} />
              </span>
            ) : (
              end && <Ended icon={END_ICON[end.mark] ?? Minus} said={end.word} at={p.settled} />
            )}
            {asks && (
              <div className="shrink-0">
                {p.kind !== 'secret' && <WithNoteRoom run={p.kind === 'run'} />}
                <div className="flex justify-end gap-2">
                  <ProposalAnswers
                    id={id}
                    kind={p.kind}
                    worktrees={worktreesOf(p, answers)}
                    refusalOnRow
                    place={p.hang?.place}
                    note={{ words: draft.trim(), taken: () => setDraft('') }}
                  />
                </div>
              </div>
            )}
          </div>
          {p.reason && (
            <section className="flex flex-col gap-1">
              <h2 className="text-xs font-medium text-muted">Why</h2>
              <p className="whitespace-pre-wrap text-fg">
                <Refs text={p.reason} />
              </p>
            </section>
          )}
          {note && (
            <section className="flex flex-col gap-1">
              <h2 className="text-xs font-medium text-muted">Note</h2>
              <p className="whitespace-pre-wrap text-fg">
                <Refs text={note} />
              </p>
            </section>
          )}
          <section className="flex flex-col gap-1">
            <h2 className="text-xs font-medium text-muted">{p.kind === 'run' ? 'Command' : 'What changes'}</h2>
            <ProposalSteps p={p} answers={answers} ended={p.state === 'approved' ? 'done' : p.state === 'open' ? undefined : 'not_run'} />
          </section>
        </div>
      </div>
      {asks && p.kind !== 'secret' && !note && <NoteBox words={draft} write={setDraft} off={answering} />}
    </div>
  );
}

/** The room of the buttons at their longest, so a note begun does not move the title beside them. */
const WithNoteRoom = ({ run }: { run: boolean }) => (
  <div aria-hidden className="invisible flex h-0 gap-2 overflow-hidden">
    <Button>Deny with note</Button>
    <Button icon={run ? <Play /> : <Check />}>Allow with note</Button>
  </div>
);
