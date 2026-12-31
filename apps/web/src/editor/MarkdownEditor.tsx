// A Markdown file a person and agents edit at once: one CodeMirror editor, edits sent a moment after typing stops, others' edits laid
// over unsent ones (@codemirror/collab: the daemon's doc.* orders, this side rebases, editor/sharedSync; without doc.*, the file itself
// with its etag, editor/fileSync). Undo walks only the person's own edits.
import { EditorState } from '@codemirror/state';
import { EditorView } from '@codemirror/view';
import { useEffect, useImperativeHandle, useRef, useState, type Ref } from 'react';
import { editorExtensions } from '#src/editor/extensions.ts';
import { fileSync } from '#src/editor/fileSync.ts';
import { setRich } from '#src/editor/livePreview.ts';
import { sharedSync } from '#src/editor/sharedSync.ts';
import type { DocSource, Make, Screen, SyncStatus } from '#src/editor/source.ts';
import { keptScroll } from '#src/ui/keptScroll.ts';

export type EditorHandle = { view: EditorView | null };

export function MarkdownEditor({
  source,
  rich,
  hint,
  onStatus,
  keep,
  ref,
}: {
  /** The name its scroll position is kept under (ui/keptScroll). */
  keep?: string;
  source: DocSource;
  rich: boolean;
  hint: string;
  onStatus: (s: SyncStatus) => void;
  ref?: Ref<EditorHandle>;
}) {
  const host = useRef<HTMLDivElement>(null);
  const view = useRef<EditorView | null>(null);
  const [ready, setReady] = useState(false);
  const status = useRef(onStatus);
  useEffect(() => {
    status.current = onStatus;
  });
  useImperativeHandle(ref, () => ({
    get view() {
      return view.current;
    },
  }));

  useEffect(() => {
    if (!host.current) return;
    const make = ({ doc, version, me, onEdit, onSave, readOnly = false }: Make) => {
      const v = new EditorView({
        parent: host.current!,
        state: EditorState.create({
          doc,
          extensions: [...editorExtensions({ hint, version, me, onEdit, onSave }), EditorState.readOnly.of(readOnly)],
        }),
      });
      view.current = v;
      setReady(true);
      // Found where it was left: the scroll offset, kept as it moves.
      const scroller = v.scrollDOM;
      const at = keep ? keptScroll.get(keep) : undefined;
      if (typeof at === 'number') requestAnimationFrame(() => (scroller.scrollTop = at));
      if (keep) scroller.addEventListener('scroll', () => keptScroll.set(keep, scroller.scrollTop), { passive: true });
      v.focus();
    };
    const screen: Screen = { make, current: () => view.current, status: (s) => status.current(s) };
    const stop = source.kind === 'shared' ? sharedSync(source, screen) : fileSync(source, screen);
    return () => {
      stop();
      view.current?.destroy();
      view.current = null;
    };
    // The source names one file; a new file is a new editor (keyed by what it was opened on).
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  // The rich look follows the prop, once the editor is there.
  useEffect(() => {
    view.current?.dispatch({ effects: setRich.of(rich) });
  }, [rich, ready]);

  return <div ref={host} className="md-editor min-h-0 flex-1 overflow-hidden" />;
}
