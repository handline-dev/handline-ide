// One workspace's settings: its secrets, its rules (each marked Changed with Reset where it differs from the cluster's) and its folders.
// The workspace page's Settings tab and Settings > Workspaces both show it.
import { Eye, Folder } from 'lucide-react';
import { useAgents, useRead } from '@handline/app-data';
import { Folders } from '#src/WorkspaceFolders.tsx';
import { Secrets } from '#src/settings/AgentSecrets.tsx';
import { RegistryRow, Section } from '#src/settings/RegistryRow.tsx';
import { WorkspaceAlways } from '#src/settings/SandboxAlways.tsx';
import { SettingsPage } from '#src/settings/SettingsPage.tsx';

/** Kept on the workspace's row and set where the workspace is drawn (its icon and tint), not here. */
const DRAWN = new Set(['icon', 'tint']);
/** The rules that name agents of the workspace. */
const NAMES_AGENTS = new Set(['land_by', 'screen_check_by']);

export function WorkspaceSettingsBody({ ws }: { ws: string }) {
  const rules = (useRead('settings.list', { workspace: ws }).data?.settings ?? []).filter(
    // An environment variable (env.<NAME>) is the workspace's environment, not a rule.
    (s) => s.scopes.includes('workspace') && !DRAWN.has(s.key) && !s.key.startsWith('env.'),
  );
  // A temp shares its agent's name and does not last, so it is no choice.
  const agents = (useAgents().data?.agents ?? []).filter((a) => a.workspace === ws && !a.hired_from).map((a) => a.key);
  const row = (s: (typeof rules)[number]) => (
    <RegistryRow key={s.key} s={s} workspace={ws} agents={NAMES_AGENTS.has(s.key) ? agents : undefined} />
  );
  const groups = [...new Set(rules.map((s) => s.group))];
  return (
    <div className="flex flex-col gap-6">
      <Secrets owner={{ workspace: ws }} />
      {groups.map((g) => (
        <Section key={g} title={g} icon={<Eye size={16} />}>
          {rules.filter((s) => s.group === g).map(row)}
        </Section>
      ))}
      <WorkspaceAlways workspace={ws} />
      <Section title="Folders" icon={<Folder size={16} />}>
        <Folders wsKey={ws} />
      </Section>
    </div>
  );
}

export function WorkspaceSettings({ ws, name }: { ws: string; name: string }) {
  return (
    <SettingsPage keep={`settings-ws-${ws}`} title={name}>
      <WorkspaceSettingsBody ws={ws} />
    </SettingsPage>
  );
}
