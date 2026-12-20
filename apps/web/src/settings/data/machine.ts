// Settings > This Mac.
import { useSetOne } from '#src/settings/data/setOne.ts';
import { useRows } from '@handline/app-core/devices';
import { usePending, useRead, useWrite, why } from '@handline/app-data';
import type { SettingKey, SettingValue } from '@handline/client';
import { choicesOf, useSettingItem } from '#src/settings/data/settingItem.ts';

/** A keep_awake value, one of the choices settings.list gives. */
export type KeepAwake = string;

export function useMachine() {
  const status = useRead('daemon.status', {});
  const awake = useSettingItem('keep_awake');
  const set = useSetOne();
  const stopAgent = useWrite('session.stop');
  const stopping = usePending('session.stop').at(-1)?.agent;
  const waking = usePending('setting.set').some((p) => p.key === 'keep_awake');
  const resources = status.data?.resources ?? null;
  // A refusal is a sentence.
  const said = (call: Promise<unknown>) =>
    call.then(
      () => {},
      (e: unknown) => {
        throw why(e);
      },
    );
  const change = <K extends SettingKey>(setting: K, value: SettingValue<K>) => said(set.setAsync(setting, value));
  return {
    loading: status.isPending || !awake.ready,
    error: status.isError,
    resources,
    /** Why the daemon starts no new work now, or null. */
    startHold: resources?.start_hold ?? null,
    awake: String(awake.value ?? ''),
    /** keep_awake's choices and label, from settings.list. */
    awakeChoices: choicesOf(awake.item),
    awakeLabel: awake.item?.label ?? '',
    agents: useRows(resources).rows.map((r) => ({ name: r.agent, cpu_pct: r.cpuPct, rss_bytes: r.rss })),
    setAwake: (v: KeepAwake) => change('keep_awake', v as SettingValue<'keep_awake'>),
    stop: (name: string) => said(stopAgent.mutateAsync({ agent: name, mode: 'close' })),
    /** The write on its way: 'awake', 'stop:<name>', or null. */
    pending: stopping ? `stop:${stopping}` : waking ? 'awake' : null,
  };
}
