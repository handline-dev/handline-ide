// A `file:` tab: Markdown in the shared editor (tools/MarkdownTab), other text in the read-only code view at the link's line, and any
// other file as a picture, a video or a Save (FileBytes).
import { useRead } from '@handline/app-data';
import { MarkdownTab } from '#src/tools/MarkdownTab.tsx';
import { useOpenable } from '#src/layout/openable.tsx';
import { fileOf } from '#src/layout/kinds.tsx';
import { CodeView, FileHeader, FileNotice } from '#src/viewer/CodeView.tsx';
import { FileBytes } from '#src/viewer/FileBytes.tsx';
import { endingWith, isBinaryPath, isMarkdownPath, isRooted, parseFileLink, splitPath } from '#src/viewer/fileTarget.ts';

export function FileTab({ agent, tab, link }: { agent: string | null; tab: string; link: string }) {
  const { path, line } = parseFileLink(link);
  if (!agent && !isRooted(path))
    return (
      <div className="flex min-h-0 min-w-0 flex-1 flex-col">
        <FileHeader path={path} copyable={false} />
        <FileNotice title="Open from an agent's chat" />
      </div>
    );
  if (isMarkdownPath(path)) return <MarkdownTab agent={agent} tab={tab} start={path} />;
  const missing = () => <Missing agent={agent} rel={path} line={line} />;
  const bytes = () => <FileBytes key={path} agent={agent} path={path} missing={missing} />;
  return isBinaryPath(path) ? bytes() : <CodeView key={path} agent={agent} path={path} line={line} missing={missing} other={bytes} />;
}

/** A file that is not there; for a worktree path, the files whose path ends with it (one written from inside a module's folder). */
function Missing({ agent, rel, line }: { agent: string | null; rel: string; line?: number }) {
  const found = useRead(
    'files.list',
    { agent: agent ?? '', query: splitPath(rel).name, limit: 200 },
    { enabled: !!agent && !isRooted(rel) },
  );
  const near = endingWith(
    (found.data?.files ?? []).map((f) => f.path),
    rel,
  ).slice(0, 8);
  return (
    <FileNotice title="File not found">
      {near.length > 0 && (
        <div className="mt-2 flex flex-col items-center gap-1">
          <p className="text-xs text-muted">Found at</p>
          {near.map((p) => (
            <Near key={p} path={p} line={line} />
          ))}
        </div>
      )}
    </FileNotice>
  );
}

function Near({ path, line }: { path: string; line?: number }) {
  const open = useOpenable(fileOf(line ? `${path}:${line}` : path));
  return (
    <button type="button" className="rounded-sm font-mono text-xs text-accent hover:underline" {...open}>
      {path}
    </button>
  );
}
