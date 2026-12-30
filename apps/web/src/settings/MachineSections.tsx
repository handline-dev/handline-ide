/* eslint-disable handline/copy -- the agreed words, which the design writes as sentences */
// The master's own Mac on its Devices page: resources, agents, shared runs and keep-awake. A refused write says why in a toast.
import { toastFailed } from '#src/ui/toastFailed.ts';
import { DeviceAgents } from '#src/settings/DeviceAgents.tsx';
import { EverythingElse } from '#src/settings/EverythingElse.tsx';
import { LOAD_EVERY_MS, useLoad } from '#src/settings/data/load.ts';
import { useRead } from '@handline/app-data';
import { DeviceResources } from '#src/settings/DeviceResources.tsx';
import { Setting } from '#src/settings/Meter.tsx';
import { SharedRuns } from '#src/settings/SharedRuns.tsx';
import { useMachine } from '#src/settings/data/machine.ts';
import { useSettingItem } from '#src/settings/data/settingItem.ts';
import { useSetOne } from '#src/settings/data/setOne.ts';
import type { DeviceRow, useDevices } from '#src/settings/data/devices.ts';
import { Segmented } from '#src/ui/Segmented.tsx';
import { Toggle } from '#src/ui/Toggle.tsx';

/** Each keep_awake choice's word; the choices come from settings.list. */
const AWAKE_WORD: Record<string, string> = { off: 'Off', on: 'On', working: 'While agents work' };

export function MachineSections({ row, q }: { row: DeviceRow; q: ReturnType<typeof useDevices> }) {
  const m = useMachine();
  const run = (go: () => Promise<unknown>) => void go().catch((e: unknown) => toastFailed('Not saved', e));
  const stopping = m.pending?.startsWith('stop:') ? m.pending.slice('stop:'.length) : null;
  // The daemon counts 100 for each core; the page says every CPU as a share of the Mac, as its own number at the top is.
  const cores = row.node?.cores;
  const load = useLoad();
  // The boxes at the top are the machine's own reading (node.status), never a sum of the processes' sizes: shared pages count once in each.
  // The status is sent on a change of state, not for each sample: read on the load's clock, the agents and what is beside them agree.
  useRead('daemon.status', {}, { refetchMs: LOAD_EVERY_MS });
  const use = m.resources && cores ? new Map(m.agents.map((a) => [a.name, { ...a, cpu_pct: a.cpu_pct / cores }])) : undefined;
  return (
    <>
      <DeviceResources node={row.node} disk={m.resources?.machine} row={row} q={q} />
      {m.startHold && !row.blockers.some((b) => b.kind === 'load') && (
        <div className="grow-in">
          <p className="text-xs text-muted">Starts are paused: {m.startHold}</p>
        </div>
      )}
      <DeviceAgents
        row={row}
        use={use}
        load={load}
        stop={{ run: (key) => run(() => m.stop(key)), pending: stopping, busy: m.pending !== null }}
      />
      {load && <EverythingElse load={load} />}
      <SharedRuns />
      <div className="divide-y divide-border rounded-xl border border-border bg-bg">
        <Setting title={m.awakeLabel}>
          <div className={m.pending === 'awake' ? 'opacity-50' : ''}>
            <Segmented
              label={m.awakeLabel}
              value={m.awake}
              options={m.awakeChoices}
              word={(v) => AWAKE_WORD[v] ?? v}
              onChange={(v) => m.pending === null && run(() => m.setAwake(v))}
            />
          </div>
        </Setting>
        <SlowWatch />
      </div>
    </>
  );
}

function SlowWatch() {
  const { item, value } = useSettingItem('slow_watch');
  const set = useSetOne();
  const turn = (on: boolean) => void set.setAsync('slow_watch', on).catch((e: unknown) => toastFailed('Not saved', e));
  return (
    <Setting title="Watch for slowness" note="Tells you when Handline is slow for several minutes, and records why">
      <Toggle label="Watch for slowness" on={value === true} disabled={!item || set.isPending} onChange={turn} />
    </Setting>
  );
}
