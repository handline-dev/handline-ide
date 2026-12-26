// The panel under a request's Deny (or an Allow with a note): words for the agent, a send at the bottom right, a refusal kept above it.
import { useRef, type ChangeEvent, type ClipboardEvent, type ReactNode } from 'react';
import { Paperclip, X } from 'lucide-react';
import { UploadChip, type Attachments } from '#src/chat/attachments.tsx';
import { FileDropArea, readDropped } from '#src/ui/fileDrop.tsx';
import { Button } from '#src/ui/Button.tsx';
import { FailureCard } from '#src/ui/FailureCard.tsx';
import { IconButton } from '#src/ui/IconButton.tsx';
import { useFitHeight } from '#src/ui/useFitHeight.ts';

export function NotePopover({
  title,
  icon,
  go,
  words,
  write,
  busy,
  refusal,
  disabled,
  onClose,
  onGo,
  attach,
}: {
  title: string;
  icon: ReactNode;
  /** The send button's words. */ go: string;
  words: string;
  write: (v: string) => void;
  busy: boolean;
  refusal: string | null;
  disabled: boolean;
  onClose: () => void;
  onGo: () => void;
  /** Pictures that go with the words: paste, drop or the clip. */
  attach?: Attachments;
}) {
  const box = useRef<HTMLTextAreaElement>(null);
  const picker = useRef<HTMLInputElement>(null);
  useFitHeight(box, words);
  const paste = (e: ClipboardEvent<HTMLTextAreaElement>) => {
    if (!attach || !e.clipboardData.files.length) return;
    e.preventDefault();
    void readDropped(e.clipboardData).then((dropped) => attach.add(dropped, box.current));
  };
  const picked = (e: ChangeEvent<HTMLInputElement>) => {
    const files = [...(e.target.files ?? [])];
    e.target.value = '';
    attach?.add(
      files.map((file) => ({ kind: 'file', name: file.name, files: [{ path: file.name, file }] })),
      box.current,
    );
  };
  const body = (
    <div className="flex w-96 flex-col gap-2">
      <div className="flex items-center gap-2 text-xs text-muted">
        <span className="flex-1">{title}</span>
        <IconButton label="Close" onClick={onClose}>
          <X size={14} />
        </IconButton>
      </div>
      <textarea
        ref={box}
        autoFocus
        value={words}
        onChange={(e) => write(e.target.value)}
        onPaste={paste}
        readOnly={busy}
        rows={3}
        aria-label={title}
        className="scrollbar-auto max-h-60 min-h-16 resize-none bg-transparent text-base text-fg outline-none placeholder:text-muted"
      />
      {attach && attach.uploads.length > 0 && (
        <div className="flex flex-wrap gap-2">
          {attach.uploads.map((d) => (
            <UploadChip key={d.key} draft={d} onRemove={() => attach.remove(d.key)} onRetry={() => attach.retry(d.key)} />
          ))}
        </div>
      )}
      {refusal && <FailureCard failure={{ line: refusal }} />}
      <div className="flex items-center justify-end gap-2">
        {attach && (
          <>
            <IconButton label="Attach pictures" onClick={() => picker.current?.click()} className="mr-auto">
              <Paperclip size={16} />
            </IconButton>
            <input ref={picker} type="file" accept="image/*" multiple hidden onChange={picked} />
          </>
        )}
        <Button variant="primary" icon={icon} busy={busy} disabled={disabled} onClick={onGo}>
          {go}
        </Button>
      </div>
    </div>
  );
  return attach ? (
    <FileDropArea take={attach.add} className="flex">
      {body}
    </FileDropArea>
  ) : (
    body
  );
}
