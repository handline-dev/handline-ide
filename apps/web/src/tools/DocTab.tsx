import { useReadAttachment } from '@handline/app-data';
import { useEffect, useState } from 'react';
import { Download } from 'lucide-react';
import { saveAttachment } from '#src/chat/MessageImages.tsx';
import { blobOf } from '#src/ui/blob.ts';
import { ScrollFade } from '#src/ui/ScrollFade.tsx';
import { LoadFailed } from '#src/ui/LoadFailed.tsx';
import { Markdown } from '#src/ui/Markdown.tsx';
import { useAction } from '#src/ui/Button.tsx';
import { Spinner } from '#src/ui/Loading.tsx';

/** A Markdown file attached to a message or a task, read in a tab (`doc:<id>/<name>`), with Save for the file itself. */
export function DocTab({ at }: { at: string }) {
  const id = at.slice(0, at.indexOf('/'));
  const name = at.slice(at.indexOf('/') + 1);
  const read = useReadAttachment();
  const [doc, setDoc] = useState<{ text: string } | { failed: unknown } | null>(null);
  const [attempt, setAttempt] = useState(0);
  useEffect(() => {
    let live = true;
    read(id)
      .then((b) => blobOf(b).text())
      .then(
        (text) => live && setDoc({ text }),
        (e: unknown) => live && setDoc({ failed: e }),
      );
    return () => void (live = false);
  }, [read, id, attempt]);
  const save = saveAttachment(read);
  const saving = useAction();
  return (
    <ScrollFade keep={`doc:${at}`} className="h-full">
      <div className="mx-auto max-w-3xl px-6 py-5 text-sm text-fg">
        <div className="mb-4 flex items-center gap-2">
          <span className="min-w-0 flex-1 truncate text-muted">{name}</span>
          <button
            type="button"
            disabled={saving.busy}
            aria-busy={saving.busy || undefined}
            onClick={() => void saving.go(() => save(id, name))}
            className="flex items-center gap-1.5 rounded-md px-2 py-1 text-xs text-muted outline-none hover:bg-hover/30 hover:text-fg focus-visible:ring-2 focus-visible:ring-accent"
          >
            {saving.busy ? <Spinner /> : <Download size={14} />}
            Save
          </button>
        </div>
        {!doc ? (
          <p className="text-muted">Loading…</p>
        ) : 'failed' in doc ? (
          <LoadFailed what={name} error={doc.failed} retry={() => setAttempt((n) => n + 1)} />
        ) : (
          <Markdown text={doc.text} />
        )}
      </div>
    </ScrollFade>
  );
}
