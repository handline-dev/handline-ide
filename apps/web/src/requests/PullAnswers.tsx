// A pull request's answers on its Requests row: Merge or Fix (an OK), Send back (words to the agent), Skip (the pull request stays open).
import { useVerdict, useWrite } from '@handline/app-data';
import type { PendingRequest, RequestsViewRow } from '@handline/client';
import { Check, Hammer, SkipForward, Undo2 } from 'lucide-react';
import { useState } from 'react';
import { useAttachments } from '#src/chat/attachments.tsx';
import { useLost } from '#src/connection/lost.ts';
import { useDiscardAsking } from '#src/requests/discardAsking.tsx';
import { NotePopover } from '#src/requests/NotePopover.tsx';
import { Button } from '#src/ui/Button.tsx';
import { Popover } from '#src/ui/Popover.tsx';
type PullAsk = NonNullable<RequestsViewRow['pull']>;

/** What the row's title says of a pull request. */
export function pullTitle(p: PullAsk): string {
  if (p.kind === 'merge') return `Merge #${p.number} · ${p.title}`;
  return p.why === 'checks_failed' ? `Checks failed ${p.tries?.max ?? 3} times · #${p.number}` : `Changes requested · #${p.number}`;
}

/** The line under the title: the failing check, the first comment, or how it stands. */
export function pullMeta(p: PullAsk): string {
  if (p.kind === 'fix' && p.why === 'changes_requested') {
    const first = p.reviews[0];
    return first ? `${first.who}: ${first.text}` : '';
  }
  if (p.kind === 'fix') return p.checks.failing.join(', ') || (p.checks.reason ?? '');
  const size = `${p.files} files +${p.added} −${p.deleted}`;
  return [p.repo, p.checks.failed ? `${p.checks.failed} checks failed` : 'Checks passed', size].join(' · ');
}

export function PullAnswers({ task, agent, pull }: { task: number; agent: string; pull: PullAsk }) {
  const lost = useLost();
  const { answer } = useVerdict(task);
  const skip = useWrite('task.discard');
  const asking = useDiscardAsking();
  const attach = useAttachments(`pull:${task}`);
  const [open, setOpen] = useState(false);
  const [words, setWords] = useState('');
  const [refusal, setRefusal] = useState<string | null>(null);
  const [busy, setBusy] = useState<'ok' | 'back' | 'skip' | null>(null);
  const run = async (which: 'ok' | 'back' | 'skip', how?: { confirm_request_work?: true }) => {
    setBusy(which);
    setRefusal(null);
    try {
      if (which === 'skip') await skip.mutateAsync({ task, ...how });
      else
        await answer({
          ok: which === 'ok',
          ready: pull.ready,
          said: which === 'back' ? words.trim() : '',
          images: which === 'back' ? attach.ids : undefined,
          confirm: async () => true,
        });
      setOpen(false);
      setWords('');
      attach.clear();
    } catch (e) {
      setRefusal(e instanceof Error ? e.message : 'Not answered');
    } finally {
      setBusy(null);
    }
  };
  const skipTask = async (anchor: HTMLElement) => {
    const how = await asking(anchor, [task]);
    if (how) await run('skip', how);
  };
  const merge = pull.kind === 'merge';
  const send = (
    <Button icon={<Undo2 />} disabled={lost}>
      Send back
    </Button>
  );
  return (
    <>
      {merge ? (
        <Popover side="bottom" align="end" open={open} onOpenChange={setOpen} trigger={send}>
          <NotePopover
            title={`Send back to ${agent}`}
            icon={<Undo2 />}
            go="Send back"
            words={words}
            write={setWords}
            busy={busy === 'back'}
            refusal={refusal}
            disabled={lost || !words.trim() || !attach.sendable}
            attach={attach}
            onClose={() => setOpen(false)}
            onGo={() => void run('back')}
          />
        </Popover>
      ) : (
        <Button icon={<SkipForward />} disabled={lost} busy={busy === 'skip'} onClick={(e) => void skipTask(e.currentTarget)}>
          Skip
        </Button>
      )}
      <Button variant="primary" icon={merge ? <Check /> : <Hammer />} disabled={lost} busy={busy === 'ok'} onClick={() => void run('ok')}>
        {merge ? 'Merge' : pull.why === 'checks_failed' ? 'Fix again' : 'Fix'}
      </Button>
    </>
  );
}

/** A row's title and meta line when it asks about a pull request. */
export function pullWords(p: PendingRequest): { title: string; meta: string } | undefined {
  const pull = 'pull' in p ? (p as RequestsViewRow).pull : undefined;
  return pull && { title: pullTitle(pull), meta: pullMeta(pull) };
}
