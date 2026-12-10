// A file that is not text, in its tab: a picture on the viewer's stage, a video in the player, any other as its name, size and Save.
import { initialMarks } from '@handline/app-core/shared';
import { classify, sentence, useFile, useReadFile } from '@handline/app-data';
import { Download } from 'lucide-react';
import { useRef, useState, type KeyboardEvent, type ReactNode, type RefObject } from 'react';
import { FileKindIcon, formatSize, saveAttachment } from '#src/chat/MessageImages.tsx';
import { Button, useAction } from '#src/ui/Button.tsx';
import { IconButton } from '#src/ui/IconButton.tsx';
import { LoadFailed } from '#src/ui/LoadFailed.tsx';
import { Spinner } from '#src/ui/Loading.tsx';
import { FileHeader, FileNotice } from '#src/viewer/CodeView.tsx';
import { badPath, splitPath } from '#src/viewer/fileTarget.ts';
import { Stage, type StageControls } from '#src/viewer/Stage.tsx';
import { ZoomTools } from '#src/viewer/ZoomTools.tsx';

export function FileBytes({ agent, path, missing }: { agent: string | null; path: string; missing: () => ReactNode }) {
  const file = useFile({ agent, path });
  const { name } = splitPath(path);
  const [zoom, setZoom] = useState(1);
  const [unplayable, setUnplayable] = useState(false);
  const controls = useRef<StageControls>(null);
  const read = useReadFile(agent);
  const save = saveAttachment(read);
  const saving = useAction();
  const saveFile = () => void saving.go(() => save(path, name));
  const picture = file.kind === 'drawn' && file.mime.startsWith('image/');
  const video = file.kind === 'drawn' && !picture && !unplayable;
  return (
    <div className="flex min-h-0 min-w-0 flex-1 flex-col">
      <FileHeader path={path}>
        {picture && (
          <span className="hidden items-center @sm:flex">
            <ZoomTools zoom={zoom} controls={controls} />
          </span>
        )}
        {(picture || video) && (
          <IconButton label="Save" busy={saving.busy} onClick={saveFile}>
            <Download size={14} />
          </IconButton>
        )}
      </FileHeader>
      {file.kind === 'loading' && <Loading read={file.read} size={file.size} />}
      {file.kind === 'failed' && <Failed error={file.error} name={name} retry={file.retry} busy={file.retrying} missing={missing} />}
      {picture && <Picture key={file.url} url={file.url} name={name} controls={controls} onZoom={setZoom} />}
      {video && (
        <div className="flex min-h-0 flex-1 items-center justify-center p-4">
          <video src={file.url} controls onError={() => setUnplayable(true)} className="max-h-full w-full rounded-md bg-fg" />
        </div>
      )}
      {(file.kind === 'other' || (file.kind === 'drawn' && !picture && !video)) && (
        <div className="flex min-w-0 flex-1 flex-col items-center justify-center gap-1 px-6 text-center text-sm">
          <FileKindIcon name={name} mime={file.mime} size={32} />
          <p className="mt-2 max-w-full font-medium text-fg [overflow-wrap:anywhere]">{name}</p>
          <p className="text-xs text-muted tabular-nums">{formatSize(file.size)}</p>
          <Button variant="primary" icon={<Download />} busy={saving.busy} onClick={saveFile} className="mt-3">
            Save
          </Button>
        </div>
      )}
    </div>
  );
}

const noop = () => {};

function Picture({
  url,
  name,
  controls,
  onZoom,
}: {
  url: string;
  name: string;
  controls: RefObject<StageControls | null>;
  onZoom: (k: number) => void;
}) {
  const image = useRef<HTMLImageElement>(null);
  const zoomOnKey = (e: KeyboardEvent) => {
    if (e.metaKey || e.ctrlKey || e.altKey) return;
    if (e.key === '0') controls.current?.fit();
    else if (e.key === '=' || e.key === '+') controls.current?.zoomBy(1.25);
    else if (e.key === '-') controls.current?.zoomBy(0.8);
  };
  return (
    <div tabIndex={0} aria-label={name} className="flex min-h-0 flex-1 p-4 outline-none" onKeyDown={zoomOnKey}>
      <Stage
        url={url}
        name={name}
        marking={false}
        marks={initialMarks()}
        dispatch={noop}
        image={image}
        onZoom={onZoom}
        controls={controls}
        onScrim={noop}
      />
    </div>
  );
}

/** A file on its way; one of several chunks says how far it is. */
function Loading({ read, size }: { read: number; size: number | null }) {
  return (
    <div aria-busy="true" className="flex flex-1 flex-col items-center justify-center gap-2 text-xs text-muted tabular-nums">
      <Spinner size={20} label="Loading the file" />
      {!!size && read < size && <span>{`${Math.floor((read / size) * 100)}% of ${formatSize(size)}`}</span>}
    </div>
  );
}

function Failed({
  error,
  name,
  retry,
  busy,
  missing,
}: {
  error: unknown;
  name: string;
  retry: () => void;
  busy: boolean;
  missing: () => ReactNode;
}) {
  const why = classify(error);
  if (why.kind === 'not_found') return missing();
  if (why.kind === 'refused' && why.gate === 'denied') return <FileNotice title={why.reason} />;
  if (badPath(error)) return <FileNotice title={sentence(why)} />;
  return (
    <div className="flex flex-1 items-center justify-center">
      <LoadFailed what={name} error={error} retry={retry} busy={busy} layout="page" />
    </div>
  );
}
