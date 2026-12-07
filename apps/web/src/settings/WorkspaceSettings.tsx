// Settings > Workspaces > one workspace: its folders, and its kept rules; its agents are under it in the menu.
import { type RuleRow, useNameOf, useWorkspaceRules } from '@handline/app-data';
import { RULE_NAMES } from '@handline/app-core/devices';
import { Folders } from '#src/WorkspaceFolders.tsx';
import { Row } from '#src/settings/RegistryRow.tsx';
import { SettingsPage } from '#src/settings/SettingsPage.tsx';

const valueOf = (r: RuleRow, nameOf: (key: string) => string) =>
  !r.on
    ? 'None'
    : r.key === 'land_by'
      ? nameOf(String(r.value))
      : Array.isArray(r.value)
        ? r.value.join(', ')
        : r.value === true
          ? 'Yes'
          : r.value === false
            ? 'No'
            : String(r.value);

const H = 'pb-1 text-xs font-medium text-muted';

export function WorkspaceSettings({ ws, name }: { ws: string; name: string }) {
  const rules = useWorkspaceRules(ws).data?.rules ?? [];
  const nameOf = useNameOf(ws);
  return (
    <SettingsPage keep={`settings-ws-${ws}`} title={name}>
      <section>
        <h2 className={H}>Folders</h2>
        <Folders wsKey={ws} />
      </section>
      <section className="flex flex-col">
        <h2 className={H}>Rules</h2>
        {rules.map((r) => (
          <Row key={r.key} label={RULE_NAMES[r.key]}>
            <span className="truncate text-muted">
              {valueOf(r, nameOf)}
              {r.on && r.source === 'machine' && ' · machine default'}
            </span>
          </Row>
        ))}
      </section>
    </SettingsPage>
  );
}
