// Settings > Cluster: the devices as one list with their load, this Mac first: agents working of all, CPU and memory as a bar and a
// percent (amber with a warning mark over 80%), the version without its hash, and Update or Latest. A row opens its page.
import { Check, ChevronRight, Crown, Download, TriangleAlert } from 'lucide-react';
import { type MouseEvent, useState } from 'react';
import type { DeviceRow, Load } from '#src/settings/data/devices.ts';
import { KIND_ICON, KIND_WORD, refused } from '#src/settings/DeviceControls.tsx';
import { Button } from '#src/ui/Button.tsx';

const HOT = 80;
const GRID = 'flex items-center gap-2';

export function ClusterHead() {
  return (
    <div className={`${GRID} border-b border-border pb-2 text-xs text-muted`}>
      <span className="min-w-0 flex-1">Device</span>
      <span className="w-24 shrink-0">Agents</span>
      <span className="w-24 shrink-0">CPU</span>
      <span className="w-24 shrink-0">Memory</span>
      <span className="w-36 shrink-0">Version</span>
      <span className="w-24 shrink-0" />
    </div>
  );
}

export function ClusterRow({
  r,
  open,
  update,
  busy,
  lit,
}: {
  r: DeviceRow;
  open: () => void;
  update: (l: Load) => Promise<void>;
  busy: boolean;
  /** Lit for a moment: it just joined. */
  lit: boolean;
}) {
  const Icon = KIND_ICON[r.kind ?? 'desktop'];
  const l = r.load;
  const on = l?.online ?? false;
  const dash = <span className="text-muted">—</span>;
  const [updating, setUpdating] = useState(false);
  const press = (e: MouseEvent) => {
    e.stopPropagation();
    if (!l || updating) return;
    setUpdating(true);
    void update(l)
      .catch(refused)
      .finally(() => setUpdating(false));
  };
  const behind = !!l?.updateTo && l.updateTo !== l.version;
  return (
    <div
      data-device={r.id}
      role="button"
      tabIndex={0}
      onClick={open}
      onKeyDown={(e) => e.key === 'Enter' && e.target === e.currentTarget && open()}
      className={`${GRID} min-h-12 cursor-default border-b border-border text-sm transition-colors duration-700 hover:bg-hover/30 ${busy ? 'opacity-50' : ''} ${lit ? 'bg-selected' : ''}`}
    >
      <span className="min-w-0 flex-1 flex min-w-0 items-center gap-2">
        <Icon size={16} role="img" aria-label={KIND_WORD[r.kind ?? 'desktop']} className="shrink-0 text-muted" />
        <span className="truncate text-fg">{r.name}</span>
        {r.master && (
          <Crown size={14} role="img" aria-label="Master" className="shrink-0 text-fg">
            <title>Master</title>
          </Crown>
        )}
        {r.here && <span className="shrink-0 text-muted">this Mac</span>}
        {l && !on && <span className="shrink-0 text-muted">offline</span>}
        {!r.runner && on && <span className="shrink-0 text-muted">controls only</span>}
      </span>
      <span className="w-24 shrink-0 tabular-nums text-fg">
        {on && l?.agents ? `${l.agents.working} working / ${l.agents.total}` : dash}
      </span>
      <span className="w-24 shrink-0">{on && l?.cpu != null ? <Bar pct={l.cpu} label="CPU" /> : dash}</span>
      <span className="w-24 shrink-0">{on && l?.mem != null ? <Bar pct={l.mem} label="Memory" /> : dash}</span>
      <span className="w-36 shrink-0 font-mono tabular-nums text-fg">{l?.version ? short(l.version) : dash}</span>
      <span className="flex w-24 shrink-0 items-center justify-end gap-2">
        {behind ? (
          <Button icon={<Download />} disabled={busy} busy={updating} onClick={press}>
            Update
          </Button>
        ) : l?.version ? (
          <span className="flex items-center gap-1 text-success">
            <Check size={14} />
            Latest
          </span>
        ) : null}
        <ChevronRight size={14} className="shrink-0 text-muted" />
      </span>
    </div>
  );
}

/** A version without its build hash. */
const short = (v: string) => v.split('+')[0];

/** A share in use as a bar and a percent; past 80% the bar is amber with a warning mark. */
function Bar({ pct, label }: { pct: number; label: string }) {
  const hot = pct > HOT;
  return (
    <span className="flex items-center gap-1.5" aria-label={`${label} ${pct}%`}>
      <span className="h-1.5 w-10 shrink-0 overflow-hidden rounded-full bg-border">
        <span className={`block h-full ${hot ? 'bg-warning' : 'bg-fg/70'}`} style={{ width: `${Math.min(pct, 100)}%` }} />
      </span>
      <span className="w-8 text-right tabular-nums text-fg">{pct}%</span>
      {hot && <TriangleAlert size={14} aria-label="High" className="shrink-0 text-warning" />}
    </span>
  );
}
