import { clockOrDay } from '#src/format/time.ts';
// A device's On/Off switch, its state as a shape and a word. Shared by the Cluster list, a device's page and the device list.
import { Circle, CircleDot, Globe, Laptop, Loader, Server, Smartphone, TriangleAlert, type LucideIcon } from 'lucide-react';
import type { ReactNode } from 'react';
import { blocksTurnOn } from '@handline/app-core/devices';
import { ago } from '@handline/app-core/shared';
import type { DeviceRow, State } from '#src/settings/data/devices.ts';
import { Toggle } from '#src/ui/Toggle.tsx';
import { confirm, prompt } from '#src/ui/modal.tsx';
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
      className={`inline-flex items-center gap-1.5 whitespace-nowrap ${row.state === 'offline' ? 'text-warning' : ''}`}
    >
      {word[row.state]}
    </span>
  );
}

/** A refused write says why, as a toast: the control itself has no room for it. */
export const refused = (e: unknown) => void toastFailed('Did not change', e);

/** What Off does, said once in its confirm. */
export const OFF_TEXT = 'Agents here finish their turn and go on on another device.';

/** Switching a device Off asks first; the last one On says that nothing new starts anywhere. */
export function confirmOff({ name, last, run }: { name: string; last: boolean; run: () => Promise<unknown> }) {
  void confirm({
    title: `Turn ${name} off?`,
    message: last ? 'No device is left on: nothing new starts. Turns in progress finish.' : OFF_TEXT,
    confirmText: 'Turn off',
    run,
  });
}

/** A device's On/Off switch: only its own person sets it; one that cannot work, or the master's before devices.list names it, is disabled. */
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
  const flip = (on: boolean) => (on ? void setOn(true).catch(refused) : confirmOff({ name: row.name, last, run: () => setOn(false) }));
  return (
    <Toggle
      on={!!row.on}
      label={`${row.name}: On or Off`}
      disabled={busy || !row.mine || (!row.on && blocksTurnOn(row.blockers)) || (row.master && !row.load)}
      onChange={flip}
    />
  );
}

const again = 'To use it again it has to be paired anew.';
const youAgain = 'This device included: it shows pairing next, with a code from the master.';

/** Runs `write` on each row in turn, past any that fail, then says in one toast how many failed and why the first did. */
export async function eachOf(rows: DeviceRow[], write: (r: DeviceRow) => Promise<unknown>, what: string) {
  const failed: unknown[] = [];
  for (const r of rows) await write(r).catch((e: unknown) => failed.push(e));
  if (!failed.length) return;
  // All failed: the caller says why where it was asked (the confirm, or a toast).
  if (failed.length === rows.length) throw failed[0];
  toast(`${failed.length} of ${rows.length} could not be ${what}: ${failedLine('', failed[0]).slice(2)}`, { tone: 'warning' });
}

export function confirmRevoke(rows: DeviceRow[], revoke: (id: string) => Promise<unknown>, done?: () => void) {
  const one = rows.length === 1 ? rows[0] : null;
  const here = rows.some((r) => r.here);
  // This device goes last, so the others are revoked before it loses its access.
  const order = [...rows.filter((r) => !r.here), ...rows.filter((r) => r.here)];
  void confirm({
    title: one ? `Revoke ${one.name}?` : `Revoke ${rows.length} devices?`,
    message: `${one ? one.name : `The ${rows.length} devices`} ${one ? 'loses its' : 'lose their'} access at once. ${here ? youAgain : one ? again : again.replace('it', 'them')}`,
    confirmText: 'Revoke',
    danger: true,
    run: async () => {
      await eachOf(order, (r) => revoke(r.id), 'revoked');
      done?.();
      // The open connection outlives the token; a reload meets the refusal and shows pairing.
      if (here) location.reload();
    },
  });
}

/** The device an agent is on, or that it is offline there and since when. */
export function DeviceLine({ device }: { device: { name: string; online: boolean; since: string | null; push: string | null } }) {
  const Icon = device.online ? Laptop : TriangleAlert;
  return (
    <span data-agent-device className="flex flex-col gap-0.5 text-xs">
      <span className={`flex items-center gap-1.5 ${device.online ? 'text-muted' : 'text-warning'}`}>
        <Icon size={12} />
        {device.online ? `On ${device.name}` : `Offline: ${device.name}${device.since ? ` since ${clockOrDay(device.since)}` : ''}`}
      </span>
      {device.push && (
        <span className="flex items-center gap-1.5 text-warning">
          <TriangleAlert size={12} />
          {device.push}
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
