// The folder a new workspace's folder, or a clone, is made in (setting projects_folder): read, changed with the folder picker (typed
// where there is none), or put back to the default.
import { useSettings, why } from '@handline/app-data';
import { useSetOne } from '#src/settings/data/setOne.ts';
import { shell } from '#src/shell.ts';
import { prompt } from '#src/ui/modal.tsx';
import { toast } from '#src/ui/toast.tsx';

export function useProjectsFolder() {
  const folder = useSettings().data?.values.projects_folder ?? '';
  const setOne = useSetOne();
  const save = (path: string | null) =>
    setOne.setAsync('projects_folder', path).catch((e: unknown) => toast(`The folder was not changed: ${why(e)}`, { tone: 'warning' }));
  const change = async () => {
    const pick = shell()?.pickFolder;
    const path = pick
      ? await pick().then(
          (r) => (r.ok ? r.path : undefined),
          () => undefined,
        )
      : (await prompt({ title: 'New project folder', initial: folder, submitText: 'Change' }))?.trim();
    if (path && path !== folder) await save(path);
  };
  return { folder, change, reset: () => void save(null) };
}
