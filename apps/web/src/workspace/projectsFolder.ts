// The folder a new workspace's folder, or a clone, is made in (setting projects_folder): read, changed with the folder picker (typed
// where there is none), or put back to the default.
import { useSetOne } from '#src/settings/data/setOne.ts';
import { useSettingItem } from '#src/settings/data/settingItem.ts';
import { shell } from '#src/shell.ts';
import { prompt } from '#src/ui/modal.tsx';
import { toastFailed } from '#src/ui/toastFailed.ts';

export function useProjectsFolder() {
  const { item, value } = useSettingItem('projects_folder');
  const folder = typeof value === 'string' ? value : '';
  const setOne = useSetOne();
  const save = (path: string | null) =>
    setOne.setAsync('projects_folder', path).catch((e: unknown) => toastFailed('The folder was not changed', e));
  const change = async () => {
    const pick = shell()?.pickFolder;
    const path = pick
      ? await pick().then(
          (r) => (r.ok ? r.path : undefined),
          () => undefined,
        )
      : (await prompt({ title: item?.label ?? '', initial: folder, submitText: 'Change' }))?.trim();
    if (path && path !== folder) await save(path);
  };
  return { folder, label: item?.label ?? '', changed: !!item?.differs, change, reset: () => void save(null) };
}
