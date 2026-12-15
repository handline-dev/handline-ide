import type { ReactNode } from 'react';
import { WorkspaceMark } from '#src/workspace/WorkspaceMark.tsx';

/** A workspace's name over its rows on a device's page. */
export function WorkspaceTitle({ ws, name, children }: { ws: string; name: string; children?: ReactNode }) {
  return (
    <h3 className="flex items-center gap-2 border-b border-border pb-2 text-sm font-semibold text-fg">
      <WorkspaceMark ws={ws} name={name} />
      <span className="truncate">{name}</span>
      {children}
    </h3>
  );
}
