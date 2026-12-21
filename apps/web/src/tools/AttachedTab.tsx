// A picture or any other file by itself in a tab (`attached:<id>/<name>`): a picture fitted to the tab, a press opening it in the viewer; any other
// file its name and size with Save, which alone saves it.
import { useAttachmentUrl, useReadAttachment } from '@handline/app-data';
import { Download } from 'lucide-react';
import { useState } from 'react';
import { FileKindIcon, formatSize, PicturesViewer, saveAttachment } from '#src/chat/MessageImages.tsx';
import { Button, useAction } from '#src/ui/Button.tsx';
import { LoadFailed } from '#src/ui/LoadFailed.tsx';
import { Spinner } from '#src/ui/Loading.tsx';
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
  return (
    <div className="flex min-w-0 flex-1 flex-col items-center justify-center gap-1 px-6 text-center text-sm">
      <FileKindIcon name={name} mime={mime} size={32} />
      <p className="mt-2 max-w-full font-medium text-fg [overflow-wrap:anywhere]">{name}</p>
      {size !== null && <p className="text-xs text-muted tabular-nums">{formatSize(size)}</p>}
      <Button
        variant="primary"
        icon={<Download />}
        busy={saving.busy}
        onClick={() => void saving.go(() => save(id, name))}
        className="mt-3"
      >
        Save
      </Button>
    </div>
  );
}
