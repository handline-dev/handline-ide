// A `file:` tab: Markdown in the shared editor (tools/MarkdownTab), other text in the read-only code view at the link's line, and any
// other file as a picture, a video or a Save (FileBytes). A path with no root is in the worktree of the agent the tab names; not there,
// or with no agent, in the folders of the workspaces.
import { classify, sentence, useFirstFile, useRead } from '@handline/app-data';
import { useEffect, useState, type ReactNode } from 'react';
import { MarkdownTab } from '#src/tools/MarkdownTab.tsx';
import { useOpenable } from '#src/layout/openable.tsx';
import { fileOf } from '#src/layout/kinds.tsx';
import { LinesLoading } from '#src/ui/Loading.tsx';
import { CodeView, FileHeader, FileNotice } from '#src/viewer/CodeView.tsx';
import { FileBytes } from '#src/viewer/FileBytes.tsx';
import { endingWith, isBinaryPath, isMarkdownPath, isRooted, parseFileLink, placesOf, splitPath } from '#src/viewer/fileTarget.ts';

export function FileTab({ agent, tab, link }: { agent: string | null; tab: string; link: string }) {
  const { path, line } = parseFileLink(link);
  // The path its agent's worktree turned out not to have.
  const [absent, setAbsent] = useState<string | null>(null);
  if (!isRooted(path) && (!agent || absent === path)) return <Elsewhere agent={agent} tab={tab} path={path} line={line} />;
  // A file that was on screen and went is told as gone; only one never there is looked for elsewhere.
  const missing = (gone?: boolean) =>
    gone || isRooted(path) ? <Missing agent={agent} rel={path} line={line} /> : <Absent onAbsent={() => setAbsent(path)} />;
  return <FileView agent={agent} tab={tab} path={path} line={line} missing={missing} />;
}

type At = { agent: string | null; tab: string; path: string; line?: number };

function FileView({ agent, tab, path, line, missing }: At & { missing: (gone?: boolean) => ReactNode }) {
  if (isMarkdownPath(path)) return <MarkdownTab key={`${agent}:${path}`} agent={agent} tab={tab} start={path} missing={missing} />;
  const bytes = () => <FileBytes key={path} agent={agent} path={path} missing={missing} />;
  return isBinaryPath(path) ? bytes() : <CodeView key={path} agent={agent} path={path} line={line} missing={missing} other={bytes} />;
}

function Absent({ onAbsent }: { onAbsent: () => void }) {
  useEffect(onAbsent);
  return null;
}

/** The file in the first place that has it (placesOf), looked for again while none does. */
function Elsewhere({ agent, tab, path, line }: At) {
  const agents = useRead('agents.list', {});
  const list = useRead('workspaces.list', {});
  const known = agents.data && list.data;
  const found = useFirstFile(known ? placesOf(path, { agent, agents: agents.data.agents, workspaces: list.data.workspaces }) : null);
  const missing = () => <Missing agent={agent} rel={path} line={line} />;
  if (found.at) return <FileView agent={found.at.agent} tab={tab} path={found.at.path} line={line} missing={missing} />;
  const error = (known ? null : (agents.error ?? list.error)) ?? found.error;
  return (
    <div className="flex min-h-0 min-w-0 flex-1 flex-col">
      <FileHeader path={path} line={line} />
      {error ? (
        <FileNotice title="Couldn't read the file" detail={sentence(classify(error))} />
      ) : found.looking ? (
        <div className="p-6">
          <LinesLoading label="Loading the file" />
        </div>
      ) : (
        missing()
      )}
    </div>
  );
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
