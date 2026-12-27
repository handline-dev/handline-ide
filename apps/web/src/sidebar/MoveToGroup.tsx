import { useGroupChange } from '@handline/app-data';
import type { AgentView, Workspace } from '@handline/client';
import { Check, Plus, Users } from 'lucide-react';
import { MenuItem, MenuSeparator, SubMenu } from '#src/ui/Menu.tsx';
import { askGroupName } from '#src/sidebar/Groups.tsx';

/** The row menu's way to a group: the workspace's groups, no group, or a new one named in the sidebar. */
export function MoveToGroup({ agent, workspace }: { agent: AgentView; workspace: Workspace | undefined }) {
  const change = useGroupChange(agent.workspace);
  if (!workspace) return null;
  const move = (group: number | null) => change.mutate({ workspace: workspace.key, op: { op: 'move', agent: agent.key, group } });
  const groups = workspace.groups ?? [];
  const here = groups.some((t) => t.id === agent.group) ? agent.group : undefined;
  const mark = (on: boolean) => (on ? <Check size={14} /> : <span className="size-3.5" />);
  return (
    <SubMenu label="Move to group" icon={<Users size={14} />}>
      {groups.map((t) => (
        <MenuItem key={t.id} icon={mark(t.id === here)} onClick={() => move(t.id)}>
          {t.name}
        </MenuItem>
      ))}
      {groups.length > 0 && <MenuSeparator />}
      <MenuItem icon={mark(here === undefined)} onClick={() => move(null)}>
        No group
      </MenuItem>
      <MenuItem icon={<Plus size={14} />} onClick={() => askGroupName(agent.workspace, agent.key)}>
        New group…
      </MenuItem>
    </SubMenu>
  );
}
