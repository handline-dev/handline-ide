// A step that read a picture: the row opens to show it, and a click on it opens the image viewer.
import { classify, sentence, useFile } from '@handline/app-data';
import { ChevronRight } from 'lucide-react';
import { useContext, useState } from 'react';
import { StepAgent } from '#src/chat/StepBody.tsx';
import { Disclosure } from '#src/ui/Disclosure.tsx';
import { splitPath } from '#src/viewer/fileTarget.ts';
import { ImageViewer } from '#src/viewer/ImageViewer.tsx';

export function ReadImageRow({ label, path }: { label: string; path: string }) {
  return (
    <Disclosure
      className="flex min-w-0 items-baseline gap-2 py-0.5 text-left text-muted hover:text-fg"
      summary={(open) => (
        <>
          <span className="min-w-0 truncate">{label}</span>
          <ChevronRight size={14} className={`shrink-0 self-center transition-transform ${open ? 'rotate-90' : ''}`} />
        </>
      )}
    >
      <Shown path={path} />
    </Disclosure>
  );
}

function Shown({ path }: { path: string }) {
  const agent = useContext(StepAgent);
  const file = useFile({ agent, path }, { thumb: true });
  const [full, setFull] = useState(false);
  const { name } = splitPath(path);
  if (file.kind === 'failed') {
    const why = classify(file.error);
    if (why.kind === 'not_found') return <p className="mt-1 mb-1.5 text-xs text-muted">{name} is no longer kept</p>;
    if (why.kind === 'refused') return <p className="mt-1 mb-1.5 text-xs [overflow-wrap:anywhere] text-muted">{sentence(why)}</p>;
    return (
      <p className="mt-1 mb-1.5 flex items-center gap-2 text-xs text-muted">
        {name} did not load
        <button type="button" onClick={file.retry} className="text-accent hover:underline">
          Try again
        </button>
      </p>
    );
  }
  if (file.kind === 'other') return <p className="mt-1 mb-1.5 text-xs text-muted">{name} is not a picture</p>;
  return (
    <div className="mt-1 mb-1.5">
      {file.kind === 'drawn' ? (
        <button type="button" onClick={() => setFull(true)} className="block overflow-hidden rounded-md border border-border">
          <img src={file.url} alt={name} className="max-h-80 max-w-full object-contain" />
        </button>
      ) : (
        <div className="h-32 w-48 animate-pulse rounded-md bg-hover/30 motion-reduce:animate-none" />
      )}
      {full && file.kind === 'drawn' && <Full agent={agent} path={path} small={file.url} onClose={() => setFull(false)} />}
    </div>
  );
}

/** The viewer on the whole picture, on its small copy until that is read. */
function Full({ agent, path, small, onClose }: { agent: string; path: string; small: string; onClose: () => void }) {
  const file = useFile({ agent, path });
  const url = file.kind === 'drawn' ? file.url : small;
  return <ImageViewer pictures={[{ url, name: splitPath(path).name }]} onClose={onClose} />;
}
