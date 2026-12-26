// An HR proposal read whole: what it does, who asked and why, each change, and Allow or Deny while it waits on the founder.
import { useState } from 'react';
import { FailureCard } from '#src/ui/FailureCard.tsx';
import { Refs } from '#src/ui/refs.tsx';
import { useDraft, usePending, useProposalNote, useProposals, useProposalWords, useRequests } from '@handline/app-data';
import { NoteBox } from '#src/requests/NoteBox.tsx';
import { KindIcon, kindOf } from '#src/requests/KindIcon.tsx';
import { ProposalAnswers } from '#src/requests/TurnQuick.tsx';
import { SandboxCard } from '#src/requests/SandboxCard.tsx';
import { ProposalSteps, useWorktreeAnswers, worktreesOf } from '#src/requests/ProposalSteps.tsx';
import { runOutcome, type RunOutcome } from '@handline/app-core/shared';
import { Check, Minus, X, type LucideIcon } from 'lucide-react';
import { Ended } from '#src/ui/Ended.tsx';
import { LinesLoading } from '#src/ui/Loading.tsx';
import { DetailHeader } from '#src/requests/DetailHeader.tsx';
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
  const [refusal, setRefusal] = useState<string | null>(null);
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
  const sandbox = asks && p.sandbox ? { ...p, sandbox: p.sandbox } : null;
  const answerButtons = (
    <ProposalAnswers
      id={id}
      kind={p.kind}
      worktrees={worktreesOf(p, answers)}
      refusalOnRow
      onRefused={setRefusal}
      place={p.hang?.place}
      note={{ words: draft.trim(), taken: () => setDraft('') }}
    />
  );
  return (
    <div className="flex h-full flex-col">
      <div className="min-h-0 flex-1 overflow-auto">
        <div className="mx-auto flex max-w-3xl flex-col gap-5 px-6 py-5 text-sm">
          <DetailHeader
            icon={<KindIcon kind={kindOf(p)} />}
            title={words.title(p)}
            tags={p.state === 'open' && <SecretTags p={p} />}
            asker={p.requested_by}
            at={p.created}
            end={
              byComment(p) ? (
                <span className="flex min-h-7 max-w-1/2 items-center text-xs">
                  <ByComment p={p} />
                </span>
              ) : (
                end && <Ended icon={END_ICON[end.mark] ?? Minus} said={end.word} at={p.settled} />
              )
            }
          />
          {sandbox && <SandboxCard p={sandbox} onRefused={setRefusal} />}
          {!sandbox && p.reason && (
            <blockquote className="border-l-2 border-border pl-4 whitespace-pre-wrap text-fg">
              <Refs text={p.reason} />
            </blockquote>
          )}
          {note && (
            <section className="flex flex-col gap-1">
              <h2 className="text-xs font-medium text-muted">Note</h2>
              <p className="whitespace-pre-wrap text-fg">
                <Refs text={note} />
              </p>
            </section>
          )}
          {!sandbox && (
            <section className="flex flex-col gap-1">
              <h2 className="text-xs font-medium text-muted">{p.kind === 'run' ? 'Command' : 'What happens'}</h2>
              <ProposalSteps p={p} answers={answers} ended={p.state === 'approved' ? 'done' : p.state === 'open' ? undefined : 'not_run'} />
            </section>
          )}
        </div>
      </div>
      {asks && refusal && (
        <div className="mx-auto w-full max-w-3xl px-6 pb-2">
          <FailureCard failure={{ line: refusal }} />
        </div>
      )}
      {asks && p.kind !== 'secret' && !sandbox && (
        <NoteBox words={draft} write={note ? undefined : setDraft} off={answering} answers={answerButtons} />
      )}
    </div>
  );
}
