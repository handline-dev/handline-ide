import { bytesText } from '@handline/app-core/shared';
// A picture or any other file by itself in a tab (`attached:<id>/<name>`): a picture fitted to the tab, a press opening it in the viewer; any other
// file its name and size with Open, in the Mac's own app for it, and Save. Neither reads the file before a press.
import { useAttachmentUrl, useReadAttachment } from '@handline/app-data';
import { Download, ExternalLink } from 'lucide-react';
import { useState } from 'react';
import { FileKindIcon, PicturesViewer, saveAttachment } from '#src/chat/MessageImages.tsx';
import { shell } from '#src/shell.ts';
import { blobOf } from '#src/ui/blob.ts';
import { Button, useAction } from '#src/ui/Button.tsx';
import { LoadFailed } from '#src/ui/LoadFailed.tsx';
import { Spinner } from '#src/ui/Loading.tsx';
import { toast } from '#src/ui/toast.tsx';
import { toastFailed } from '#src/ui/toastFailed.ts';
import { FileNotice } from '#src/viewer/CodeView.tsx';

export function AttachedTab({ at }: { at: string }) {
  const id = at.slice(0, at.indexOf('/'));
  const name = at.slice(at.indexOf('/') + 1);
  const [attempt, setAttempt] = useState(0);
  // Its small copy says what it is, and stands in for the picture until that is read.
  const small = useAttachmentUrl(id, { thumb: true, attempt });
  if (small.gone) return <FileNotice title={small.removed ? 'Deleted' : 'File not found'} />;
  if (small.failed)
    return (
      <div className="flex flex-1 items-center justify-center">
        <LoadFailed what={name} retry={() => setAttempt((n) => n + 1)} layout="page" />
      </div>
    );
  if (!small.mime)
    return (
      <div className="grid flex-1 place-items-center text-muted">
        <Spinner size={20} label={`Loading ${name}`} />
      </div>
    );
  if (small.mime.startsWith('image/')) return <Picture id={id} name={name} small={small.url} />;
  return <OtherFile id={id} name={name} mime={small.mime} size={small.size} />;
}

function Picture({ id, name, small }: { id: string; name: string; small: string | null }) {
  const { url } = useAttachmentUrl(id, { thumb: false });
  const [viewing, setViewing] = useState(false);
  return (
    <>
      <button
        type="button"
        title={name}
        onClick={() => setViewing(true)}
        className="flex min-h-0 min-w-0 flex-1 cursor-zoom-in p-3 outline-none focus-visible:ring-2 focus-visible:ring-accent focus-visible:ring-inset"
      >
        <img src={url ?? small ?? undefined} alt={name} className="size-full object-contain" />
      </button>
      <PicturesViewer pictures={[{ id, name }]} open={viewing ? id : null} onClose={() => setViewing(false)} />
    </>
  );
}

function OtherFile({ id, name, mime, size }: { id: string; name: string; mime: string; size: number | null }) {
  const read = useReadAttachment();
  const save = saveAttachment(read);
  const saving = useAction();
  const opening = useAction();
  // Absent in a browser; a file that can run is only saved.
  const opens = !!shell()?.openFile && !!shell()?.opensFile?.(name);
  const open = async () => {
    const file = await read(id).catch((e: unknown) => void toastFailed(`${name} did not open`, e));
    if (!file) return;
    const bytes = new Uint8Array(await blobOf(file).arrayBuffer());
    const r = await shell()!.openFile!({ name, bytes });
    if (!r.ok) toast(`${name} did not open`, { tone: 'warning' });
  };
  return (
    <div className="flex min-w-0 flex-1 flex-col items-center justify-center gap-1 px-6 text-center text-sm">
      <FileKindIcon name={name} mime={mime} size={32} />
      <p className="mt-2 max-w-full font-medium text-fg [overflow-wrap:anywhere]">{name}</p>
      {size !== null && <p className="text-xs text-muted tabular-nums">{bytesText(size)}</p>}
      <div className="mt-3 flex gap-2">
        {opens && (
          <Button variant="primary" icon={<ExternalLink />} busy={opening.busy} onClick={() => void opening.go(open)}>
            Open
          </Button>
        )}
        <Button
          variant={opens ? 'secondary' : 'primary'}
          icon={<Download />}
          busy={saving.busy}
          onClick={() => void saving.go(() => save(id, name))}
        >
          Save
        </Button>
      </div>
    </div>
  );
}
