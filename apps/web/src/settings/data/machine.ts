// Settings > This Mac. Write keys: 'agents_memory_max_gb', 'awake', 'record', 'load_per_core_pct', 'ram_free_min_pct', 'stop:<name>'.
import { useSetOne } from '#src/settings/data/setOne.ts';
import { DEFAULT_LIMITS, useRows, type Limits } from '@handline/app-core/devices';
import { useRead, useWrite } from '@handline/app-data';
import type { SettingKey, SettingValue } from '@handline/client';
import { useKeyed } from '#src/settings/data/keyed.ts';

export type KeepAwake = 'off' | 'on' | 'working';

export function useMachine() {
  const status = useRead('daemon.status', {});
  const settings = useRead('settings.get', {});
  const set = useSetOne();
  const stopAgent = useWrite('session.stop');
  const { pending, run } = useKeyed();
  const resources = status.data?.resources ?? null;
  const values = settings.data?.values;
  const limits: Limits = {
    load_per_core_pct: values?.load_per_core_pct ?? DEFAULT_LIMITS.load_per_core_pct,
    ram_free_min_pct: values?.ram_free_min_pct ?? DEFAULT_LIMITS.ram_free_min_pct,
  };
  const change = <K extends SettingKey>(key: string, setting: K, value: SettingValue<K>) =>
    run(key, () => set.setAsync(setting, value)).then(() => {});
  return {
    loading: status.isPending || settings.isPending,
    error: status.isError || settings.isError,
    resources,
    /** Why the daemon starts no new work now, or null. */
    startHold: resources?.start_hold ?? null,
    limits,
    awake: values?.keep_awake ?? 'off',
    /** Agents mid-turn: what keep-awake "working" holds the machine for. */
    working: status.data?.agents.by_state.running ?? 0,
    agents: useRows(resources).rows.map((r) => ({ name: r.agent, cpu_pct: r.cpuPct, rss_bytes: r.rss })),
    /** chat_transcript_rows: each turn's tool calls and text are stored for the chat's folded record. */
    record: values?.chat_transcript_rows ?? false,
    setRecord: (on: boolean) => change('record', 'chat_transcript_rows', on),
    setAwake: (v: KeepAwake) => change('awake', 'keep_awake', v),
    setLimit: (key: keyof Limits, n: number) => change(key, key, n),
    /** The agents' most memory together, in GB; 0 is off. */
    agentsMemoryMax: values?.agents_memory_max_gb ?? 0,
    setMemoryMax: (n: number) => change('agents_memory_max_gb', 'agents_memory_max_gb', n),
    stop: (name: string) => run(`stop:${name}`, () => stopAgent.mutateAsync({ agent: name, mode: 'close' })).then(() => {}),
    pending,
  };
}
