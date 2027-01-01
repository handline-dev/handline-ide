// A secret ask's body, the same in the chat card and on Requests: one line per name, by what it asks (a field or "kept" with Replace to
// add, the mode it moves between, or Delete), and Deny with Save, Delete when every line deletes, or Allow when nothing is added. A value stays in this card only until it is saved, then is dropped; it never reaches the agent.
import {
  classify,
  secretOpen,
  secretValuesToSave,
  sentence,
  settledOf,
  useProposalAnswer,
  wasSaid,
  useWrite,
  type Settled,
} from '@handline/app-data';
import { secretVerb } from '@handline/app-core/requests';
import { day } from '@handline/app-core/shared';
import type { Proposal } from '@handline/client';
import { ArrowRight, Ban, Check, Eye, EyeOff, Trash2 } from 'lucide-react';
import { useState } from 'react';
import { useLost } from '#src/connection/lost.ts';
import { Button } from '#src/ui/Button.tsx';
import { Ended } from '#src/ui/Ended.tsx';
import { SettledEnded } from '#src/ui/SettledEnded.tsx';
import { SecretValue } from '#src/ui/SecretValue.tsx';
import { toast } from '#src/ui/toast.tsx';

type Ask = NonNullable<Proposal['secret']>;
type Name = Ask['names'][number];

export function SecretAsk({ p, ask, answerable }: { p: Proposal; ask: Ask; answerable: boolean }) {
  const [values, setValues] = useState<Record<string, string>>({});
  const [files, setFiles] = useState<Record<string, string | undefined>>({});
  const [replacing, setReplacing] = useState<Set<string>>(() => new Set());
  const save = useWrite('proposal.secret_save');
  // Answered elsewhere before this press: the daemon's sentence takes the buttons' place; what was typed stays where it was.
  const [elsewhere, setElsewhere] = useState<Settled | null>(null);
  // Answered by this press: what it did, in the buttons' place.
  const [done, setDone] = useState<{ word: string; icon: typeof Check; at: string } | null>(null);
  const { asked, answer } = useProposalAnswer(p.id);
  const lost = useLost();
  const open = (n: Name) => secretOpen(n, replacing);
  const ready = ask.names.every((n) => !open(n) || !!values[n.name]);
  const deletes = secretVerb(ask) === 'delete';
  const adds = ask.names.some((n) => n.op === 'add');
  const busy = save.isPending || !!asked;
  const words = { approved: deletes ? 'Deleted' : adds ? 'Saved' : 'Allowed' };
  // How it stands when decided on another device or earlier: the proposal itself says.
  const listed: Settled | null =
    p.state === 'open' || !p.settled ? null : { reason: '', same: true, outcome: p.state, device: null, at: p.settled };
  const ended = !!elsewhere || !!done || !!listed; // what was typed goes with the buttons
  const put = (name: string, value: string, file?: string) => {
    setValues((v) => ({ ...v, [name]: value }));
    setFiles((f) => ({ ...f, [name]: file }));
  };
  const clear = () => {
    setValues({});
    setFiles({});
  };
  const send = () =>
    save.mutate(
      { proposal: p.id, subject: p.subject, values: secretValuesToSave(ask.names, values, replacing) },
      {
        onSuccess: () => {
          clear();
          setDone({ word: deletes ? 'Deleted' : 'Saved', icon: deletes ? Trash2 : Check, at: new Date().toISOString() });
        },
        onError: (e) => {
          const settled = settledOf(e);
          if (settled) setElsewhere(settled);
          else if (!wasSaid(e)) toast(`Did not save: ${sentence(classify(e))}`, { tone: 'warning' });
        },
      },
    );
  const decide = async (verdict: 'approve' | 'reject') => {
    const r = await answer(verdict);
    if (r.end === 'refused' && r.said && !r.told) toast(`Did not answer: ${r.said}`, { tone: 'warning' });
    if (r.end === 'taken')
      setDone(
        verdict === 'approve'
          ? { word: 'Allowed', icon: Check, at: new Date().toISOString() }
          : { word: 'Denied', icon: Ban, at: new Date().toISOString() },
      );
  };
  return (
    <div className="flex flex-col">
      <div className="flex flex-col border-t border-border">
        {ask.names.map((n) => (
          <div key={n.name} className="flex min-h-10 items-center gap-3 border-b border-border py-1">
            <span className={`min-w-0 flex-1 truncate font-mono ${n.op === 'remove' ? 'text-muted line-through' : ''}`}>{n.name}</span>
            {n.op !== 'add' ? (
              <Change n={n} />
            ) : !answerable ? (
              n.kept_at && <span className="text-muted">kept · {day(n.kept_at)}</span>
            ) : ended ? null : open(n) ? (
              <SecretValue
                name={n.name}
                input={{ value: values[n.name] ?? '', file: files[n.name] }}
                set={(v) => put(n.name, v.value, v.file)}
                className="w-56"
              />
            ) : (
              <span className="flex items-center gap-2">
                <span className="text-muted">kept · {day(n.kept_at!)}</span>
                <Button onClick={() => setReplacing(new Set([...replacing, n.name]))}>Replace</Button>
              </span>
            )}
          </div>
        ))}
      </div>
      {ended && (
        <div className="flex justify-end pt-3">
          {done ? (
            <Ended icon={done.icon} said={done.word} at={done.at} />
          ) : (
            (elsewhere ?? listed) && <SettledEnded settled={(elsewhere ?? listed)!} words={words} />
          )}
        </div>
      )}
      {answerable && !ended && (
        <div className="flex justify-end gap-2 pt-3 max-sm:*:flex-1">
          <Button disabled={lost || busy} busy={asked === 'reject'} onClick={() => void decide('reject')}>
            Deny
          </Button>
          {adds || deletes ? (
            <Button
              variant={deletes ? 'danger' : 'primary'}
              icon={deletes ? <Trash2 /> : <Check />}
              disabled={lost || !ready || busy}
              busy={save.isPending}
              onClick={send}
            >
              {deletes ? 'Delete' : 'Save'}
            </Button>
          ) : (
            <Button
              variant="primary"
              icon={<Check />}
              disabled={lost || busy}
              busy={asked === 'approve'}
              onClick={() => void decide('approve')}
            >
              Allow
            </Button>
          )}
        </div>
      )}
    </div>
  );
}

/** What a remove or a mode row does: "kept · <date>" then Delete, or the mode it moves from and to. */
function Change({ n }: { n: Name }) {
  if (n.op === 'remove')
    return (
      <span className="flex items-center gap-2">
        {n.kept_at && <span className="text-muted">kept · {day(n.kept_at)}</span>}
        <span className="flex items-center gap-1 text-danger">
          <Trash2 size={12} />
          Delete
        </span>
      </span>
    );
  return (
    <span className="flex items-center gap-1 text-xs">
      <Mode runsOnly={!!n.from_runs_only} className="text-muted line-through" />
      <ArrowRight size={12} className="mx-1 text-muted" />
      <Mode runsOnly={n.runs_only} />
    </span>
  );
}

function Mode({ runsOnly, className = '' }: { runsOnly: boolean; className?: string }) {
  return (
    <span className={`flex items-center gap-1 ${className}`}>
      {runsOnly ? <EyeOff size={12} /> : <Eye size={12} />}
      {runsOnly ? 'Hidden from agent' : 'Visible to agent'}
    </span>
  );
}
