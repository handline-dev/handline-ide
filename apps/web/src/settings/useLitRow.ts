import { useEffect, useState } from 'react';
import { useRead } from '@handline/app-data';
import { rowId } from '#src/settings/RegistryRow.tsx';

/** Scrolls to the setting's row a link or Cmd-K named and lights it for a moment. */
export function useLitRow(key: string | undefined) {
  const [on, setOn] = useState(key);
  const loaded = !!useRead('settings.list', {}).data;
  useEffect(() => {
    if (!key || !loaded) return;
    document.getElementById(rowId(key))?.scrollIntoView({ block: 'center' });
    const t = setTimeout(() => setOn(undefined), 1500);
    return () => clearTimeout(t);
  }, [key, loaded]);
  return on;
}
