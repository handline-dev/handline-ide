// One setting changed at one scope through setting.set, the one write of a single value: null puts it back to its default there.
import { useWrite } from '@handline/app-data';

export type Scope = { agent?: string; workspace?: string; device?: string };

export function useSetOne() {
  const w = useWrite('setting.set');
  const params = (key: string, value: unknown, scope: Scope = {}) =>
    value === null ? { key, reset: true, ...scope } : { key, value, ...scope };
  return {
    set: (key: string, value: unknown, scope?: Scope) => w.mutate(params(key, value, scope)),
    setAsync: (key: string, value: unknown, scope?: Scope) => w.mutateAsync(params(key, value, scope)),
    isPending: w.isPending,
    error: w.error,
  };
}
