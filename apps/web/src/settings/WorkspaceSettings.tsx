// One workspace's settings: its secrets, its rules (each marked Changed with Reset where it differs from the cluster's) and its folders.
// The workspace page's Settings tab and Settings > Workspaces both show it.
import { useAgents, useRead } from '@handline/app-data';
import { Folders } from '#src/WorkspaceFolders.tsx';
import { Secrets } from '#src/settings/AgentSecrets.tsx';
import { RegistryRow, Section } from '#src/settings/RegistryRow.tsx';
import { SettingsPage } from '#src/settings/SettingsPage.tsx';

/** Kept on the workspace's row and set where the workspace is drawn, not here. */
const DRAWN = 'Workspace';
/** The rules on how work is reviewed and merged; every other rule is about the workspace's agents. */
const REVIEW = 'Review';

export function WorkspaceSettingsBody({ ws }: { ws: string }) {
  const rules = (useRead('settings.list', { workspace: ws }).data?.settings ?? []).filter(
    (s) => s.group !== DRAWN && s.group !== 'Environment',
  );
  const agents = (useAgents().data?.agents ?? []).filter((a) => a.workspace === ws).map((a) => a.key);
  const row = (s: (typeof rules)[number]) => (
    <RegistryRow key={s.key} s={s} workspace={ws} choices={s.key === 'land_by' ? agents : undefined} />
  );
  const review = rules.filter((s) => s.group === REVIEW);
  const rest = rules.filter((s) => s.group !== REVIEW);
  return (
    <div className="flex flex-col gap-6">
      <Secrets owner={{ workspace: ws }} />
      {review.length > 0 && <Section title="Review">{review.map(row)}</Section>}
      {rest.length > 0 && <Section title="Agents">{rest.map(row)}</Section>}
      <Section title="Folders">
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
