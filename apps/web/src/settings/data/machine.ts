// Settings > This Mac.
import { useSetOne } from '#src/settings/data/setOne.ts';
import { useRows } from '@handline/app-core/devices';
import { usePending, useRead, useWrite, why } from '@handline/app-data';
import type { SettingKey, SettingValue } from '@handline/client';

export type KeepAwake = 'off' | 'on' | 'working';

export function useMachine() {
  const status = useRead('daemon.status', {});
  const settings = useRead('settings.get', {});
  const set = useSetOne();
  const stopAgent = useWrite('session.stop');
  const stopping = usePending('session.stop').at(-1)?.agent;
  const waking = usePending('setting.set').some((p) => p.key === 'keep_awake');
  const resources = status.data?.resources ?? null;
  const values = settings.data?.values;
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
    loading: status.isPending || settings.isPending,
    error: status.isError || settings.isError,
    resources,
    /** Why the daemon starts no new work now, or null. */
    startHold: resources?.start_hold ?? null,
    awake: values?.keep_awake ?? 'off',
    /** Agents mid-turn: what keep-awake "working" holds the machine for. */
    working: status.data?.agents.by_state.running ?? 0,
    agents: useRows(resources).rows.map((r) => ({ name: r.agent, cpu_pct: r.cpuPct, rss_bytes: r.rss })),
    /** chat_transcript_rows: each turn's tool calls and text are stored for the chat's folded record. */
    record: values?.chat_transcript_rows ?? false,
    setAwake: (v: KeepAwake) => change('keep_awake', v),
    stop: (name: string) => said(stopAgent.mutateAsync({ agent: name, mode: 'close' })),
    /** The write on its way: 'awake', 'stop:<name>', or null. */
    pending: stopping ? `stop:${stopping}` : waking ? 'awake' : null,
  };
}
