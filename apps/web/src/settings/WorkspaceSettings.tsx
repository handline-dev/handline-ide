// Settings > Workspaces > one workspace: its folders, and its rules, each editable, marked Changed with Reset where it differs from the
// cluster's; its agents are under it in the menu.
import { useAgents, useRead } from '@handline/app-data';
import { Folders } from '#src/WorkspaceFolders.tsx';
import { RegistryRow, Section } from '#src/settings/RegistryRow.tsx';
import { SettingsPage } from '#src/settings/SettingsPage.tsx';

/** Kept on the workspace's row and set where the workspace is drawn, not here. */
const DRAWN = 'Workspace';

export function WorkspaceSettings({ ws, name }: { ws: string; name: string }) {
  const rules = (useRead('settings.list', { workspace: ws }).data?.settings ?? []).filter(
    (s) => s.group !== DRAWN && s.group !== 'Environment',
  );
  const agents = (useAgents().data?.agents ?? []).filter((a) => a.workspace === ws).map((a) => a.key);
  return (
    <SettingsPage keep={`settings-ws-${ws}`} title={name}>
      <Section title="Folders">
        <Folders wsKey={ws} />
      </Section>
      {rules.length > 0 && (
        <Section title="Rules">
          {rules.map((s) => (
            <RegistryRow key={s.key} s={s} workspace={ws} choices={s.key === 'land_by' ? agents : undefined} />
          ))}
        </Section>
      )}
    </SettingsPage>
  );
}
