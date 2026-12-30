// A device's On/Off switch, its state as a shape and a word. Shared by the Cluster list, a device's page and the device list.
import {
  Circle,
  CircleDot,
  Clock,
  Globe,
  Laptop,
  Loader,
  Power,
  Server,
  Smartphone,
  Trash2,
  TriangleAlert,
  type LucideIcon,
} from 'lucide-react';
import type { ReactNode } from 'react';
import { blocksTurnOn } from '@handline/app-core/devices';
import { ago, clockOrDay } from '@handline/app-core/shared';
import { isPaired, type DeviceRow, type State } from '#src/settings/data/devices.ts';
import { Toggle } from '#src/ui/Toggle.tsx';
import { confirmAt } from '#src/ui/confirmAt.tsx';
import { confirm, prompt } from '#src/ui/modal.tsx';
import { countOne, newTally, toastSettledSummary } from '#src/ui/settledSummary.ts';
import { toast } from '#src/ui/toast.tsx';
import { failedLine, toastFailed } from '#src/ui/toastFailed.ts';

export const KIND_WORD = {
  ios: 'iPhone / iPad',
  android: 'Android',
  web: 'Browser',
  desktop: 'Desktop',
  mac: 'Mac',
  server: 'Server',
} as const;
export const KIND_ICON: Record<keyof typeof KIND_WORD, LucideIcon> = {
  ios: Smartphone,
  android: Smartphone,
  web: Globe,
  desktop: Laptop,
  mac: Laptop,
  server: Server,
};

/** The state's word with its own shape, never colour alone. */
export function StateWord({ row }: { row: Pick<DeviceRow, 'state' | 'since'> }) {
  const word: Record<State, ReactNode> = {
    on: (
      <>
        <CircleDot size={12} /> On
      </>
    ),
    off: (
      <>
        <Circle size={12} /> Off
      </>
    ),
    offline: (
      <>
        <TriangleAlert size={12} /> {row.since ? `Offline since ${clockOrDay(row.since)}` : 'Offline'}
      </>
    ),
    starting: (
      <>
        <Loader size={12} /> Starting…
      </>
    ),
    connected: <>Connected</>,
    seen: <>{row.since ? `Seen ${ago(row.since)}` : 'Never seen'}</>,
  };
  return (
    <span
      data-state={row.state}
      className={`inline-flex items-center gap-1.5 whitespace-nowrap ${row.state === 'offline' ? 'text-warning-text' : ''}`}
    >
      {word[row.state]}
    </span>
  );
}

/** A refused write says why, as a toast: the control itself has no room for it. */
export const refused = (e: unknown) => void toastFailed('Did not change', e);

/** What Off does, said once in its confirm. */
export const OFF_TEXT = 'Agents finish the turn, then move';

/** Switching a device Off asks first; the last one On says that nothing new starts anywhere. */
export function confirmOff({
  anchor,
  name,
  last,
  run,
}: {
  anchor: HTMLElement | null;
  name: string;
  last: boolean;
  run: () => Promise<unknown>;
}) {
  void askAt(anchor, {
    title: `Turn ${name} off?`,
    message: last ? 'None left on · nothing new starts' : OFF_TEXT,
    confirmText: 'Turn off',
    icon: <Power />,
    run,
  });
}

/** A device's On/Off switch: only a caller the daemon allows sets it; one that cannot work, or the master's before it has a device, is disabled. */
export function OnSwitch({
  row,
  setOn,
  busy,
  last = false,
}: {
  row: DeviceRow;
  setOn: (on: boolean) => Promise<unknown>;
  busy: boolean;
  /** It is the only device On: Off asks as All devices does. */
  last?: boolean;
}) {
  const flip = (on: boolean, el: HTMLElement) =>
    on ? void setOn(true).catch(refused) : confirmOff({ anchor: el, name: row.name, last, run: () => setOn(false) });
  return (
    <Toggle
      on={!!row.on}
      label={`${row.name}: On or Off`}
      disabled={busy || !row.may.includes('switch') || (!row.on && blocksTurnOn(row.blockers)) || !isPaired(row)}
      onChange={flip}
    />
  );
}

/** Runs `write` on each row in turn, past any that fail, then says in one toast how many failed and why the first did. */
export async function eachOf(rows: DeviceRow[], write: (r: DeviceRow) => Promise<unknown>, what: string) {
  const failed: unknown[] = [];
  const tally = newTally();
  for (const r of rows) await countOne(tally, () => write(r)).catch((e: unknown) => failed.push(e));
  if (rows.length > 1) toastSettledSummary(tally, what);
  if (!failed.length) return;
  // All failed: the caller says why where it was asked (the confirm, or a toast).
  if (failed.length === rows.length) throw failed[0];
  toast(`${failed.length} of ${rows.length} not ${what}: ${failedLine('', failed[0]).slice(2)}`, { tone: 'warning' });
}

/** A popover at the pressed control; a row's context menu has none, so it asks in the centred window. */
const askAt = (anchor: HTMLElement | null, options: Parameters<typeof confirm>[0]) =>
  anchor ? confirmAt(anchor, options) : confirm(options);

export function confirmRevoke({
  anchor,
  rows,
  revoke,
  done,
}: {
  anchor: HTMLElement | null;
  rows: DeviceRow[];
  revoke: (id: string) => Promise<unknown>;
  done?: () => void;
}) {
  const one = rows.length === 1 ? rows[0] : null;
  const here = rows.some((r) => r.here);
  // This device goes last, so the others are revoked before it loses its access.
  const order = [...rows.filter((r) => !r.here), ...rows.filter((r) => r.here)];
  void askAt(anchor, {
    title: one ? `Remove ${one.name}?` : `Remove ${rows.length} devices?`,
    message: here && one ? 'This Mac loses access at once' : one ? 'It loses access at once' : 'They lose access at once',
    confirmText: 'Remove',
    icon: <Trash2 />,
    danger: true,
    run: async () => {
      await eachOf(order, (r) => revoke(r.id), 'removed');
      done?.();
      // The open connection outlives the token; a reload meets the refusal and shows pairing.
      if (here) location.reload();
    },
  });
}

/** The device an agent is on, or that it is offline there and since when. */
export function DeviceLine({ device }: { device: { name: string; online: boolean; since: string | null; uncopied: string | null } }) {
  const Icon = device.online ? Laptop : TriangleAlert;
  return (
    <span data-agent-device className="-mt-4 flex flex-col gap-0.5 px-1 text-xs">
      <span className={`flex items-center gap-1.5 ${device.online ? 'text-muted' : 'text-warning-text'}`}>
        <Icon size={12} />
        {device.online ? `On ${device.name}` : `Offline: ${device.name}${device.since ? ` since ${clockOrDay(device.since)}` : ''}`}
      </span>
      {device.uncopied && (
        <span className="flex items-center gap-1.5 text-muted">
          <Clock size={12} />
          {device.uncopied}
        </span>
      )}
    </span>
  );
}

/** The owner names a device again, as the cluster is renamed. */
export async function askRename(row: Pick<DeviceRow, 'name'>, rename: (name: string) => Promise<unknown>) {
  const next = (await prompt({ title: `Rename ${row.name}`, initial: row.name, submitText: 'Rename' }))?.trim();
  if (!next || next === row.name) return;
  rename(next).catch((e: unknown) => toastFailed('It was not renamed', e));
}
