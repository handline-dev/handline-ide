// One setting changed at one scope through setting.set, the one write of a single value: null puts it back to its default there.
import { useWrite } from '@handline/app-data';
import type { SettingKey, SettingValue } from '@handline/client';

export type Scope = { agent?: string; workspace?: string; device?: string; account?: string };

/** target: writes for the same one (an account's name) go in order. */
export function useSetOne(target?: string) {
  const w = useWrite('setting.set', target);
  const params = <K extends SettingKey>(key: K, value: SettingValue<K> | null, scope: Scope = {}) =>
    value === null ? { key, reset: true, ...scope } : { key, value, ...scope };
  return {
    set: <K extends SettingKey>(key: K, value: SettingValue<K> | null, scope?: Scope) => w.mutate(params(key, value, scope)),
    setAsync: <K extends SettingKey>(key: K, value: SettingValue<K> | null, scope?: Scope) => w.mutateAsync(params(key, value, scope)),
    isPending: w.isPending,
    error: w.error,
  };
}
