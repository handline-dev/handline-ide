/* eslint-disable handline/copy -- the owner-approved Settings design's words */
// Settings > General: this app's version and updates, and where new projects go.
import { FolderOpen } from 'lucide-react';
import { Block, Setting } from '#src/settings/Meter.tsx';
import { SettingsPage } from '#src/settings/SettingsPage.tsx';
import { UpdatesBlock } from '#src/settings/UpdatesBlock.tsx';
import { Button, useAction } from '#src/ui/Button.tsx';
import { tilde } from '#src/format/path.ts';
import { useProjectsFolder } from '#src/workspace/projectsFolder.ts';

/** Where a new workspace's folder is made; workspaces made before stay where they are. */
function ProjectsFolder() {
  const p = useProjectsFolder();
  const shown = tilde(p.folder);
  const changing = useAction();
  return (
    <Block title="Workspaces" icon={<FolderOpen size={16} />}>
      <Setting title={p.label}>
        <div className="flex min-w-0 items-center gap-2">
          <span
            className="min-w-0 truncate rounded-md border border-border bg-surface px-2 py-1 font-mono text-sm text-fg"
            title={p.folder}
          >
            {shown}
          </span>
          {p.changed && <Button onClick={p.reset}>Reset</Button>}
          <Button busy={changing.busy} onClick={() => void changing.go(p.change)}>
            Change…
          </Button>
        </div>
      </Setting>
    </Block>
  );
}

export function GeneralTab() {
  return (
    <SettingsPage keep="settings-general" title="General" about="This app's version and where new workspaces go.">
      <UpdatesBlock />
      <ProjectsFolder />
    </SettingsPage>
  );
}
