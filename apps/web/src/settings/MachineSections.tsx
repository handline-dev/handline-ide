// The master's own Mac on its Devices page: resources, agents, shared runs and keep-awake. A refused write says why in a toast.
import { pct } from '#src/format/count.ts';
import { toastFailed } from '#src/ui/toastFailed.ts';
import { useNameOf } from '@handline/app-data';
import { Bot, Cpu, HardDrive, MemoryStick, TriangleAlert } from 'lucide-react';
import type { ReactNode } from 'react';
import { bytesText, LOW_DISK_BYTES } from '@handline/app-core/devices';
import { Block, Setting } from '#src/settings/Meter.tsx';
import { Bar, toneOf, type Tone } from '#src/ui/Meter.tsx';
import { hotTone } from '#src/settings/ClusterList.tsx';
import { SharedRuns } from '#src/settings/SharedRuns.tsx';
import { useMachine } from '#src/settings/data/machine.ts';
import type { Load } from '#src/settings/data/devices.ts';
import { Button } from '#src/ui/Button.tsx';
import { Segmented } from '#src/ui/Segmented.tsx';

const AWAKE = ['off', 'on', 'working'] as const;
const AWAKE_WORD = { off: 'Off', on: 'On', working: 'While agents work' } as const;

function Row({
  icon,
  label,
  pct,
  low,
  lowWord,
  tone,
  children,
}: {
  icon: ReactNode;
  label: string;
  pct: number;
  low?: boolean;
  lowWord?: string;
  /** Its colour when not the share rule's (the Cluster list's, for CPU and memory). */
  tone?: Tone;
  children: ReactNode;
}) {
  return (
    <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-sm" data-resource={label}>
      <span className="text-muted">{icon}</span>
      <span className="w-16 shrink-0">{label}</span>
      <Bar pct={pct} tone={tone ?? toneOf(pct, low)} />
      <span className="w-64 shrink-0 text-right tabular-nums">
        {low && (
          <span className="mr-2 inline-flex items-center gap-1 text-xs text-danger">
            <TriangleAlert size={12} />
            {lowWord}
          </span>
        )}
        {children}
      </span>
    </div>
  );
}

/** `load`: the reading the Cluster row shows, which the CPU, memory and agents here read too. */
export function MachineSections({ load }: { load: Load | null }) {
  const nameOf = useNameOf();
  const m = useMachine();
  const send = (key: string, go: () => Promise<unknown>) => {
    const done = go();
    done.catch((e: unknown) => toastFailed('Not saved', e));
    return done;
  };
  const run = (key: string, go: () => Promise<unknown>) => void send(key, go);
  const r = m.resources;
  const mc = r?.machine;
  const diskUsed = mc ? pct(mc.disk_total_bytes - mc.disk_free_bytes, mc.disk_total_bytes) : 0;
  const diskLow = !!mc && mc.disk_free_bytes < LOW_DISK_BYTES;
  const cpu = load?.cpu ?? null;
  const mem = load?.mem ?? null;
  const keys = load?.agents?.keys ?? [];
  const use = new Map(m.agents.map((a) => [a.name, a]));
  const sum = (k: 'cpu_pct' | 'rss_bytes') => keys.reduce((t, n) => t + (use.get(n)?.[k] ?? 0), 0);
  return (
    <>
      <Block
        title="Resources"

        note={r?.start_hold ? `Starts are paused: ${r.start_hold}` : undefined}
      >
        {mc && r ? (
          <div className="flex flex-col gap-3">
            {cpu !== null && (
              <Row icon={<Cpu size={16} />} label="CPU" pct={Math.min(100, cpu)} tone={hotTone(cpu)}>
                {cpu}% busy {load?.cores ? <span className="text-muted">· {load.cores} cores</span> : null}
              </Row>
            )}
            {mem !== null && (
              <Row icon={<MemoryStick size={16} />} label="Memory" pct={mem} tone={hotTone(mem)}>
                {mem}% used {load?.ramTotal ? <span className="text-muted">of {bytesText(load.ramTotal)}</span> : null}
              </Row>
            )}
            <Row icon={<HardDrive size={16} />} label="Disk" pct={diskUsed} low={diskLow} lowWord="Disk low">
              {bytesText(mc.disk_total_bytes - mc.disk_free_bytes)} used{' '}
              <span className="text-muted">of {bytesText(mc.disk_total_bytes)}</span>
            </Row>
          </div>
        ) : (
          <p className="text-sm text-muted">Not reported yet</p>
        )}
      </Block>

      <Block
        title="Agents"

        note={r ? `${keys.length} running · CPU ${Math.round(sum('cpu_pct'))}% · ${bytesText(sum('rss_bytes'))}` : undefined}
      >
        <div className="flex flex-col gap-2">
          {keys.length === 0 && <p className="text-sm text-muted">No agents running</p>}
          {keys.map((name) => {
            const key = `stop:${name}`;
            const a = use.get(name);
            return (
              <div key={name} className={`flex items-center gap-3 text-sm ${m.pending === key ? 'opacity-50' : ''}`}>
                <Bot size={14} className="shrink-0 text-muted" />
                <span className="min-w-0 flex-1 truncate">{nameOf(name)}</span>
                <span className="w-24 text-right tabular-nums text-muted">{a ? `${Math.round(a.cpu_pct)}% of a core` : ''}</span>
                <span className="w-16 text-right tabular-nums text-muted">{a ? bytesText(a.rss_bytes) : ''}</span>
                <Button
                  busy={m.pending === key}
                  disabled={m.pending !== null}
                  onClick={() => run(key, () => m.stop(name))}
                  aria-label={`Stop ${nameOf(name)}`}
                >
                  Stop
                </Button>
              </div>
            );
          })}
        </div>
      </Block>

      <SharedRuns />

      <Block title="Power">
        <Setting title="Keep awake" note="Closing the lid still sleeps it">
          <div className={m.pending === 'awake' ? 'opacity-50' : ''}>
            <Segmented
              label="Keep awake"
              value={m.awake}
              options={AWAKE}
              word={(v) => AWAKE_WORD[v] + (v === 'working' ? ` (${m.working})` : '')}
              onChange={(v) => m.pending === null && run('awake', () => m.setAwake(v))}
            />
          </div>
        </Setting>
      </Block>
    </>
  );
}
