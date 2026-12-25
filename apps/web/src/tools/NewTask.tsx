// New task: give an agent a task from the Tasks tab, as a form: To, Title, Details, attach, Give.
import { withImages } from '@handline/app-core/shared';
import { knownAttachments, useAgents, useNameOf, useWrite } from '@handline/app-data';
import { ArrowRight, ChevronDown, Paperclip, Plus } from 'lucide-react';
import { useKept } from '@handline/app-react';
import { useContext, useEffect, useRef, useState, type ChangeEvent } from 'react';
import { PaneAgent } from '#src/layout/openTab.tsx';
import { FolderChip, tellTooMany, UploadChip, useAttachments } from '#src/chat/attachments.tsx';
import { Button } from '#src/ui/Button.tsx';
import { Field, Input } from '#src/ui/Field.tsx';
import { FileDropArea } from '#src/ui/fileDrop.tsx';
import { IconButton } from '#src/ui/IconButton.tsx';
import { ModalFrame, openModal } from '#src/ui/modal.tsx';
import { NamePicker } from '#src/ui/NamePicker.tsx';

const LIKELY = 6;
const TITLE_MAX = 80;
/** From this length the title shows how close it is to the limit. */
const TITLE_NEAR = 60;

/** The button on the Tasks tab's filter row; `agent` is the one the tab names, picked to start with. */
export function NewTaskButton({ agent, onGiven }: { agent: string | null; onGiven: () => void }) {
  // The workspace the tab is seen from: its agents read bare in the picker and come first in a search.
  const pane = useContext(PaneAgent);
  const seenFrom = agent ?? pane;
  const here = useAgents().data?.agents.find((a) => a.key === seenFrom)?.workspace;
  const open = () =>
    void openModal<boolean>((close) => <NewTask agent={agent} here={here} close={close} />).then((given) => given && onGiven());
  return (
    <Button size="md" variant="ghost" icon={<Plus size={14} />} className="ml-auto" onClick={open}>
      New task
    </Button>
  );
}

function NewTask({ agent, here, close }: { agent: string | null; here?: string; close: (given?: boolean) => void }) {
  const [to, setTo] = useKept('new-task:to', agent);
  // Kept as the files are: closed without giving, the next New task opens with them.
  const [title, setTitle, dropTitle] = useKept('new-task:title', '', { persist: true });
  const [details, setDetails, dropDetails] = useKept('new-task:body', '', { persist: true });
  const [requestId] = useState(() => `new-task:${crypto.randomUUID()}`);
  const attach = useAttachments('new-task');
  const picker = useRef<HTMLInputElement>(null);
  const give = useWrite('task.new');
  // Closed while the task is on its way, its files go with it: the next New task starts empty.
  const giving = useRef(false);
  // Given: its fields empty only once the sheet has faded out and unmounted, not while it still shows.
  const given = useRef(false);
  useEffect(
    () => () => {
      if (giving.current) attach.clear();
      if (given.current) {
        dropTitle();
        dropDetails();
      }
    },
    // clear is the same for the box whatever render it is from
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [],
  );
  const ready = !!to && !!title.trim() && attach.sendable;
  const send = () => {
    if (!to || !ready) return;
    if (attach.over) return tellTooMany();
    const known = knownAttachments(attach.ids);
    const files = attach.ids.map((id) => ({ id, name: known.find((a) => a.id === id)?.name ?? '' }));
    giving.current = true;
    give.mutate(
      { owner: to, title: title.trim(), body: withImages(details, files), request_id: requestId },
      {
        onSuccess: () => {
          attach.clear();
          given.current = true;
          close(true);
        },
        onSettled: () => {
          giving.current = false;
        },
      },
    );
  };
  const picked = (e: ChangeEvent<HTMLInputElement>) => {
    const files = [...(e.target.files ?? [])];
    e.target.value = '';
    attach.add(files.map((file) => ({ kind: 'file', name: file.name, files: [{ path: file.name, file }] })));
  };
  return (
    <ModalFrame
      title="New task"
      size="lg"
      onClose={() => close()}
      footer={
        <>
          <IconButton label="Attach files" onClick={() => picker.current?.click()} className="mr-auto">
            <Paperclip size={16} />
          </IconButton>
          <input ref={picker} type="file" multiple hidden onChange={picked} />
          <Button variant="primary" icon={<ArrowRight size={14} />} iconEnd busy={give.isPending} disabled={!ready} onClick={send}>
            Give
          </Button>
        </>
      }
    >
      <FileDropArea take={attach.add} className="flex flex-col gap-3">
        <div className="flex flex-col gap-1">
          <span className="text-xs font-medium text-muted">To</span>
          <ToPicker to={to} here={here} onPick={setTo} />
        </div>
        <div className="relative">
          <Field label="Title">
            <Input autoFocus value={title} maxLength={TITLE_MAX} onChange={(e) => setTitle(e.target.value)} />
          </Field>
          {title.length >= TITLE_NEAR && (
            <span className="absolute top-0 right-0 text-xs text-muted tabular-nums">
              {title.length}/{TITLE_MAX}
            </span>
          )}
        </div>
        <Field label="Details">
          <textarea
            value={details}
            rows={5}
            onChange={(e) => setDetails(e.target.value)}
            className="w-full resize-none rounded-md border border-border bg-bg px-2 py-1.5 text-sm text-fg outline-none focus:border-accent"
          />
        </Field>
        {(attach.uploads.length > 0 || attach.folders.length > 0) && (
          <div className="flex flex-wrap gap-2">
            {attach.uploads.map((d) => (
              <UploadChip key={`u${d.key}`} draft={d} onRemove={() => attach.remove(d.key)} onRetry={() => attach.retry(d.key)} />
            ))}
            {attach.folders.map((d) => (
              <FolderChip
                key={`f${d.key}`}
                draft={d}
                onRemove={() => attach.removeFolder(d.key)}
                onRetry={() => attach.retryFolder(d.key)}
              />
            ))}
          </div>
        )}
      </FileDropArea>
    </ModalFrame>
  );
}

function ToPicker({ to, here, onPick }: { to: string | null; here?: string; onPick: (to: string) => void }) {
  const nameOf = useNameOf(here);
  const agents = useAgents().data?.agents ?? [];
  const everyone = agents.map((a) => a.key);
  return (
    <NamePicker
      trigger={
        <button
          type="button"
          className={`flex h-8 w-full items-center justify-between rounded-md border border-border bg-bg px-2 text-sm ${to ? 'text-fg' : 'text-muted'}`}
        >
          {to ? nameOf(to) : 'Pick an agent'}
          <ChevronDown size={14} className="text-muted" />
        </button>
      }
      everyone={everyone}
      likely={everyone.slice(0, LIKELY)}
      label={nameOf}
      own={(k) => !!here && agents.find((a) => a.key === k)?.workspace === here}
      onPick={onPick}
    />
  );
}
