// A step that read a picture the founder attached: the row opens to show it, and a click on it opens the image viewer.
import { useAttachmentUrl } from '@handline/app-data';
import { ChevronRight } from 'lucide-react';
import { useState } from 'react';
import { Disclosure } from '#src/ui/Disclosure.tsx';
import { ImageViewer } from '#src/viewer/ImageViewer.tsx';

/** The attachment a read path names (`…/.handline/attachments/<id>.png`), null for any other file: only attachments can be shown here. */
export function readAttachment(path: string): { id: string; name: string } | null {
  const m = /\/\.handline\/attachments\/(?<id>[0-9a-f]{16})\.(?:png|jpe?g|gif|webp)$/i.exec(path)?.groups?.id;
  return m ? { id: m, name: path.split('/').at(-1)! } : null;
}

export function ReadImageRow({ label, pic }: { label: string; pic: { id: string; name: string } }) {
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
      <Shown pic={pic} />
    </Disclosure>
  );
}

function Shown({ pic }: { pic: { id: string; name: string } }) {
  const [attempt, setAttempt] = useState(0);
  // The thumb's own cache entry: the viewer reads the full picture under another, so closing it leaves this one alone.
  const { url, gone, removed, failed } = useAttachmentUrl(pic.id, { thumb: true, attempt });
  const [full, setFull] = useState(false);
  if (gone || removed) return <p className="mt-1 mb-1.5 text-xs text-muted">{pic.name} is no longer kept</p>;
  if (failed)
    return (
      <p className="mt-1 mb-1.5 flex items-center gap-2 text-xs text-muted">
        {pic.name} did not load
        <button type="button" onClick={() => setAttempt((n) => n + 1)} className="text-accent hover:underline">
          Try again
        </button>
      </p>
    );
  return (
    <div className="mt-1 mb-1.5">
      {url ? (
        <button type="button" onClick={() => setFull(true)} className="block overflow-hidden rounded-md border border-border">
          <img src={url} alt={pic.name} className="max-h-80 max-w-full object-contain" />
        </button>
      ) : (
        <div className="h-32 w-48 animate-pulse rounded-md bg-hover/30 motion-reduce:animate-none" />
      )}
      {full && <ImageViewer pictures={[{ id: pic.id, name: pic.name }]} onClose={() => setFull(false)} />}
    </div>
  );
}
