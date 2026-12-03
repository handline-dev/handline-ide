// Whether an agent stays on the account it is on: its own account_split (manual pins it, auto lets the daemon move it), else the
// shared one. Unpinning back to what the shared value says clears the agent's own, so it follows that again.
import { useSetOne } from '#src/settings/data/setOne.ts';
import { useSettings } from '@handline/app-data';

export function useAccountPin(agent: string) {
  const settings = useSettings(agent);
  const save = useSetOne();
  const own = settings.data?.overrides?.account_split;
  const shared = (settings.data?.values as Record<string, unknown> | undefined)?.account_split ?? 'auto';
  const pinned = (own ?? shared) === 'manual';
  return {
    ready: settings.isSuccess,
    pinned,
    saving: save.isPending,
    error: save.error,
    set: (pin: boolean) => {
      const value = pin ? 'manual' : 'auto';
      save.set('account_split', value === shared ? null : value, { agent });
    },
  };
}
