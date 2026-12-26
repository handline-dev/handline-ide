// Settings > Agent defaults > Sandbox: what a workspace's agents were always allowed beyond their sandbox, each taken off by its ×.
import { useRead, useWrite } from '@handline/app-data';
import { FolderPen, Globe, ShieldCheck, SquareTerminal, X, type LucideIcon } from 'lucide-react';
import { Row } from '#src/settings/RegistryRow.tsx';
import { uuid } from '#src/ui/uuid.ts';

const KIND: Record<'host' | 'command' | 'write' | 'cert', { icon: LucideIcon; word: string }> = {
  host: { icon: Globe, word: 'Reach' },
  command: { icon: SquareTerminal, word: 'Run' },
  write: { icon: FolderPen, word: 'Write' },
  cert: { icon: ShieldCheck, word: 'Certificate check' },
};

/** One row per workspace that has entries; × takes one off at once, and its next ask is put again. None anywhere, nothing. */
export function SandboxAlways() {
  const workspaces = useRead('workspaces.list', {}).data?.workspaces ?? [];
  return (
    <>
      {workspaces.map((w) => (
        <Workspace key={w.key} workspace={w.key} name={workspaces.length > 1 ? w.name : undefined} />
      ))}
    </>
  );
}

function Workspace({ workspace, name }: { workspace: string; name?: string }) {
  const entries = useRead('sandbox.always', { workspace }).data?.entries ?? [];
  const remove = useWrite('sandbox.always_remove');
  const drop = (e: (typeof entries)[number]) => remove.mutate({ workspace, kind: e.kind, value: e.value, request_id: uuid() });
  if (!entries.length) return null;
  return (
    <Row label={name ? `Always allowed · ${name}` : 'Always allowed'}>
      <ul style={{ gridTemplateColumns: 'repeat(4, auto)' }} className="grid min-w-0 items-center gap-x-2">
        {entries.map((e) => {
          const { icon: Icon, word } = KIND[e.kind];
          return (
            <li key={`${e.kind} ${e.value}`} className="col-span-4 grid min-h-8 grid-cols-subgrid items-center">
              <code className="min-w-0 truncate pr-2 font-mono text-sm text-fg">{e.value}</code>
              <span className="flex shrink-0 items-center gap-1 text-xs text-muted">
                <Icon size={14} aria-hidden />
                {word}
              </span>
              <button
                type="button"
                aria-label={`Stop always allowing ${e.value || word}`}
                onClick={() => drop(e)}
                className="rounded p-1 text-muted hover:text-fg"
              >
                <X size={14} />
              </button>
            </li>
          );
        })}
      </ul>
    </Row>
  );
}
