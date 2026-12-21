// A text file, read-only: its path on top with find and copy, the text with line numbers and colours, opened at the link's line.
import { openSearchPanel } from '@codemirror/search';
import { EditorState, Text } from '@codemirror/state';
import { EditorView } from '@codemirror/view';
import { Copy, Search } from 'lucide-react';
import { useEffect, useImperativeHandle, useRef, useState, type ReactNode, type Ref } from 'react';
import { diffChanges } from '#src/editor/diff.ts';
import { langOf } from '#src/ui/code.tsx';
import { copy } from '#src/ui/copy.ts';
import { IconButton } from '#src/ui/IconButton.tsx';
import { LinesLoading } from '#src/ui/Loading.tsx';
import { codeExtensions, lineStart } from '#src/viewer/codeExtensions.ts';
import { splitPath } from '#src/viewer/fileTarget.ts';
import { useFileText } from '#src/viewer/useFileText.ts';

type Handle = { view: EditorView | null };

const size = (n: number) => (n >= 1 << 20 ? `${(n / (1 << 20)).toFixed(1)} MB` : `${Math.ceil(n / 1024)} KB`);

export function CodeView({
  agent,
  path,
  line,
  missing,
  other,
}: {
  agent: string | null;
  path: string;
  line?: number;
  missing: (gone?: boolean) => ReactNode;
  /** In this view's place, for a file that is not text. */
  other: () => ReactNode;
}) {
  const read = useFileText(agent, path);
  const editor = useRef<Handle>(null);
  const find = () => {
    const v = editor.current?.view;
    if (v) openSearchPanel(v);
  };
  if (read.kind === 'other') return other();
  return (
    <div className="flex min-h-0 min-w-0 flex-1 flex-col">
      <FileHeader path={path} line={line}>
        {read.kind === 'shown' && read.truncated && (
          <span className="shrink-0 rounded-sm bg-surface px-1.5 py-0.5 text-xs text-muted">
            First 1 MB of {size(read.size)}, read-only
          </span>
        )}
        {read.kind === 'shown' && (
          <IconButton label="Find" shortcut="file.find" onClick={find}>
            <Search size={14} />
          </IconButton>
        )}
      </FileHeader>
      {read.kind === 'loading' && (
        <div className="p-6">
          <LinesLoading label="Loading the file" />
        </div>
      )}
      {read.kind === 'missing' && missing(read.gone)}
      {read.kind === 'refused' && <FileNotice title={read.reason} />}
      {read.kind === 'failed' && <FileNotice title="Couldn't read the file" detail={read.message} />}
      {read.kind === 'shown' && <CodeEditor ref={editor} text={read.text} lang={langOf(path)} line={line} />}
    </div>
  );
}

/** The bar over a file: its folder dimmed and its name, copied by a click or by Copy path, and what the caller adds. */
export function FileHeader({ path, line, children }: { path: string; line?: number; children?: ReactNode }) {
  const { dir, name } = splitPath(path);
  const copyPath = () => void copy(path, 'the path', { say: true });
  return (
    <div className="flex h-9 shrink-0 items-center gap-2 border-b border-border px-3 text-sm">
      <button
        type="button"
        title={path}
        aria-label={`Copy path ${path}`}
        onClick={copyPath}
        className="min-w-0 cursor-pointer truncate rounded-sm text-left font-mono text-xs hover:underline"
      >
        <span className="text-muted">{dir}</span>
        <span className="text-fg">{name}</span>
        {line ? <span className="text-muted">:{line}</span> : null}
      </button>
      <span className="flex-1" />
      {children}
      <IconButton label="Copy path" onClick={copyPath}>
        <Copy size={14} />
      </IconButton>
    </div>
  );
}

/** Why a file is not shown, in the tab's middle: a label, what to do next (`children`), and the daemon's own words behind Details. */
export function FileNotice({ title, detail, children }: { title: string; detail?: string; children?: ReactNode }) {
  return (
    <div className="flex flex-1 flex-col items-center justify-center gap-2 px-6 text-center text-sm">
      <p className="max-w-full font-medium text-fg [overflow-wrap:anywhere]">{title}</p>
      {children}
      {detail && (
        <details className="max-w-md text-xs text-muted">
          <summary className="mx-auto w-fit cursor-pointer rounded-sm hover:text-fg">Details</summary>
          <pre className="mt-1 font-mono [overflow-wrap:anywhere] whitespace-pre-wrap">{detail}</pre>
        </details>
      )}
    </div>
  );
}

/** The text in a read-only CodeMirror. Made once with the first text; a later text is laid in as its changes, so the place stays. */
function CodeEditor({ text, lang, line, ref }: { text: string; lang?: string; line?: number; ref: Ref<Handle> }) {
  const host = useRef<HTMLDivElement>(null);
  const view = useRef<EditorView | null>(null);
  const [first] = useState(text);
  useImperativeHandle(ref, () => ({
    get view() {
      return view.current;
    },
  }));
  useEffect(() => {
    if (!host.current) return;
    const doc = Text.of(first.split(/\r\n?|\n/));
    const v = new EditorView({ parent: host.current, state: EditorState.create({ doc, extensions: codeExtensions({ lang, doc, line }) }) });
    view.current = v;
    if (line) {
      const at = lineStart(doc, line);
      v.dispatch({ selection: { anchor: at }, effects: EditorView.scrollIntoView(at, { y: 'center' }) });
    }
    return () => {
      v.destroy();
      view.current = null;
    };
  }, [first, lang, line]);
  useEffect(() => {
    const v = view.current;
    const now = v?.state.doc.toString();
    const next = text.replace(/\r\n?/g, '\n');
    if (v && now !== undefined && now !== next) v.dispatch({ changes: diffChanges(now, next) });
  }, [text]);
  return <div ref={host} className="code-view min-h-0 flex-1" />;
}
