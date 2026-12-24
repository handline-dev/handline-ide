import { useTeamChange } from '@handline/app-data';
import type { AgentView, Workspace } from '@handline/client';
import { Check, Plus, Users } from 'lucide-react';
import { MenuItem, MenuSeparator, SubMenu } from '#src/ui/Menu.tsx';
import { askTeamName } from '#src/sidebar/Teams.tsx';

/** The row menu's way to a team: the workspace's teams, no team, or a new one named in the sidebar. */
export function MoveToTeam({ agent, workspace }: { agent: AgentView; workspace: Workspace | undefined }) {
  const change = useTeamChange(agent.workspace);
  if (!workspace) return null;
  const move = (team: number | null) => change.mutate({ workspace: workspace.key, op: { op: 'move', agent: agent.key, team } });
  const teams = workspace.teams ?? [];
  const here = teams.some((t) => t.id === agent.team) ? agent.team : undefined;
  const mark = (on: boolean) => (on ? <Check size={14} /> : <span className="size-3.5" />);
  return (
    <SubMenu label="Move to team" icon={<Users size={14} />}>
      {teams.map((t) => (
        <MenuItem key={t.id} icon={mark(t.id === here)} onClick={() => move(t.id)}>
          {t.name}
        </MenuItem>
      ))}
      {teams.length > 0 && <MenuSeparator />}
      <MenuItem icon={mark(here === undefined)} onClick={() => move(null)}>
        No team
      </MenuItem>
      <MenuItem icon={<Plus size={14} />} onClick={() => askTeamName(agent.workspace, agent.key)}>
        New team…
      </MenuItem>
    </SubMenu>
  );
}
