// A secret ask's body, the same in the chat card and on Requests: one line per name, by what it asks (a field or "kept" with Replace to
// add, the mode it moves between, or Delete), and Deny or Save (Delete when every line deletes). A value stays in this card only until it is saved, then is dropped; it never reaches the agent.
import { classify, sentence, useProposalAnswer, useWrite } from '@handline/app-data';
import { secretVerb } from '@handline/app-core/requests';
import { day } from '@handline/app-core/shared';
import type { Proposal } from '@handline/client';
import { ArrowRight, Check, File as FileIcon, Trash2, X } from 'lucide-react';
import { useRef, useState } from 'react';
import { useLost } from '#src/connection/lost.ts';
import { Button } from '#src/ui/Button.tsx';
import { Input, control } from '#src/ui/Field.tsx';
import { toast } from '#src/ui/toast.tsx';

type Ask = NonNullable<Proposal['secret']>;
type Name = Ask['names'][number];

export function SecretAsk({ p, ask, answerable }: { p: Proposal; ask: Ask; answerable: boolean }) {
  const [values, setValues] = useState<Record<string, string>>({});
  const [files, setFiles] = useState<Record<string, string>>({});
  const [replacing, setReplacing] = useState<Set<string>>(() => new Set());
  const save = useWrite('proposal.secret_save');
  const { asked, answer } = useProposalAnswer(p.id);
  const lost = useLost();
  const open = (n: Name) => n.op === 'add' && (!n.kept_at || replacing.has(n.name));
  const ready = ask.names.every((n) => !open(n) || !!values[n.name]);
  const deletes = secretVerb(ask) === 'delete';
  const busy = save.isPending || !!asked;
  const put = (name: string, value: string, file?: string) => {
    setValues((v) => ({ ...v, [name]: value }));
    setFiles((f) => ({ ...f, [name]: file ?? '' }));
  };
  const clear = () => {
    setValues({});
    setFiles({});
  };
  const send = () =>
    save.mutate(
      { proposal: p.id, subject: p.subject, values: Object.fromEntries(Object.entries(values).filter(([, v]) => v)) },
      { onSuccess: clear, onError: (e) => toast(`Did not save: ${sentence(classify(e))}`, { tone: 'warning' }) },
    );
  const deny = async () => {
    const r = await answer('reject');
    if (r.end === 'refused' && r.said) toast(`Did not answer: ${r.said}`, { tone: 'warning' });
  };
  return (
    <div className="flex flex-col">
      <div className="flex flex-col border-t border-border">
        {ask.names.map((n) => (
          <div key={n.name} className="flex min-h-10 items-center gap-3 border-b border-border py-1">
            <span className="min-w-0 flex-1 truncate font-mono">{n.name}</span>
            {n.op === 'mode' ? (
              <ModeChange to={n.runs_only} />
            ) : n.op === 'remove' ? (
              <span className="flex items-center gap-1.5 text-danger">
                <Trash2 size={14} />
                Delete
              </span>
            ) : !answerable ? (
              n.kept_at && <span className="text-muted">kept · {day(n.kept_at)}</span>
            ) : open(n) ? (
              <Field n={n} value={values[n.name] ?? ''} file={files[n.name]} put={put} />
            ) : (
              <span className="flex items-center gap-2">
                <span className="text-muted">kept · {day(n.kept_at!)}</span>
                <Button onClick={() => setReplacing(new Set([...replacing, n.name]))}>Replace</Button>
              </span>
            )}
          </div>
        ))}
      </div>
      {answerable && (
        <div className="flex justify-end gap-2 pt-3 max-sm:*:flex-1">
          <Button disabled={lost || busy} busy={asked === 'reject'} onClick={() => void deny()}>
            Deny
          </Button>
          <Button
            variant={deletes ? 'danger' : 'primary'}
            icon={deletes ? <Trash2 /> : <Check />}
            disabled={lost || !ready || busy}
            busy={save.isPending}
            onClick={send}
          >
            {deletes ? 'Delete' : 'Save'}
          </Button>
        </div>
      )}
    </div>
  );
}

/** A mode change: where it is kept now, muted, an arrow, and where it goes. */
function ModeChange({ to }: { to: boolean }) {
  const mode = (runsOnly: boolean) => (runsOnly ? 'Hidden from agent' : 'Agent env');
  return (
    <span className="flex items-center gap-1.5">
      <span className="text-muted">{mode(!to)}</span>
      <ArrowRight size={14} className="text-muted" aria-label="to" />
      <span className="text-fg">{mode(to)}</span>
    </span>
  );
}

const fileBox = `${control} flex items-center gap-2`;

/** A password box, or for a file value a Choose file field of the same width that then shows the file's name with ×. */
function Field({
  n,
  value,
  file,
  put,
}: {
  n: Name;
  value: string;
  file?: string;
  put: (name: string, value: string, file?: string) => void;
}) {
  const picker = useRef<HTMLInputElement>(null);
  const pick = async (input: HTMLInputElement) => {
    const f = input.files?.[0];
    input.value = '';
    if (f) put(n.name, await f.text(), f.name);
  };
  if (!n.file)
    return (
      <Input
        type="password"
        autoComplete="off"
        aria-label={`${n.name} value`}
        placeholder="Paste value"
        value={value}
        className="w-56!"
        onChange={(e) => put(n.name, e.target.value)}
      />
    );
  return (
    <span className="w-56">
      {file ? (
        <span className={fileBox}>
          <FileIcon size={14} className="shrink-0 text-muted" />
          <span className="min-w-0 flex-1 truncate">{file}</span>
          <button type="button" aria-label="Remove file" className="text-muted hover:text-fg" onClick={() => put(n.name, '')}>
            <X size={14} />
          </button>
        </span>
      ) : (
        <button type="button" className={`${fileBox} justify-center hover:bg-hover`} onClick={() => picker.current?.click()}>
          <FileIcon size={14} className="text-muted" />
          Choose file
        </button>
      )}
      <input ref={picker} type="file" hidden onChange={(e) => void pick(e.target)} />
    </span>
  );
}
