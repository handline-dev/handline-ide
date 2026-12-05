// A `file:` tab: Markdown in the shared editor (tools/MarkdownTab), other text in the read-only code view at the link's line.
import { useRead } from '@handline/app-data';
import { Copy } from 'lucide-react';
import type { ReactNode } from 'react';
import { MarkdownTab } from '#src/tools/MarkdownTab.tsx';
import { Button } from '#src/ui/Button.tsx';
import { copy } from '#src/ui/copy.ts';
import { useOpenable } from '#src/layout/openable.tsx';
import { fileOf } from '#src/layout/kinds.tsx';
import { CodeView, FileHeader, FileNotice } from '#src/viewer/CodeView.tsx';
import { endingWith, isBinaryPath, isMarkdownPath, parseFileLink, splitPath } from '#src/viewer/fileTarget.ts';

export function FileTab({ agent, tab, link }: { agent: string | null; tab: string; link: string }) {
  const { path, line } = parseFileLink(link);
  if (!agent)
    return (
      <Framed path={path}>
        <FileNotice title="Open from an agent's chat" />
      </Framed>
    );
  if (isMarkdownPath(path)) return <MarkdownTab agent={agent} tab={tab} start={path} />;
  if (isBinaryPath(path))
    return (
      <Framed path={path}>
        <FileNotice title="Not a text file">
          <CopyPath path={path} />
        </FileNotice>
      </Framed>
    );
  return <CodeView key={path} agent={agent} path={path} line={line} missing={() => <Missing agent={agent} rel={path} line={line} />} />;
}

function Framed({ path, children }: { path: string; children: ReactNode }) {
  return (
    <div className="flex min-h-0 min-w-0 flex-1 flex-col">
      <FileHeader path={path} copyable={false} />
      {children}
    </div>
  );
}

/** A file that is not there; for a worktree path, the files whose path ends with it (one written from inside a module's folder). */
function Missing({ agent, rel, line }: { agent: string; rel: string; line?: number }) {
  const inWorktree = !rel.startsWith('/') && !rel.startsWith('~');
  const found = useRead('files.list', { agent, query: splitPath(rel).name, limit: 200 }, { enabled: inWorktree });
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

/** The next step for a file this tab cannot show: take its path elsewhere. */
function CopyPath({ path }: { path: string }) {
  return (
    <Button size="sm" icon={<Copy />} onClick={() => void copy(path, 'the path', { say: true })}>
      Copy path
    </Button>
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
