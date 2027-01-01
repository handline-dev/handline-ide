// A device's kind, its state as a shape and a word, and the questions asked about devices.
import { tellFailedRows, wasSaid } from '@handline/app-data';
import type { Store } from '@handline/app-core/shared';
import { Clock, Globe, Laptop, Loader, Server, Smartphone, Trash2, TriangleAlert, type LucideIcon } from 'lucide-react';
import type { ReactNode } from 'react';
import { ago, clockOrDay } from '@handline/app-core/shared';
import type { DeviceRow, State } from '#src/settings/data/devices.ts';
import { confirmAt } from '#src/ui/confirmAt.tsx';
import { confirm, prompt } from '#src/ui/modal.tsx';
import { countOne, newTally, toastSettledSummary } from '#src/ui/settledSummary.ts';
import { sayFailedRows } from '#src/ui/sayFailedRows.ts';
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

/** The state's word with its own shape, never colour alone; a machine that is online says nothing. */
export function StateWord({ row }: { row: Pick<DeviceRow, 'state' | 'since'> }) {
  if (row.state === 'online') return null;
  const word: Record<Exclude<State, 'online'>, ReactNode> = {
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

/** Runs `write` (`inline`) on each row in turn, past any that fail, then says the failures once for all of them. */
export async function eachOf(rows: DeviceRow[], write: (r: DeviceRow) => Promise<unknown>, by: { what: string; store: Store }) {
  const { what, store } = by;
  const failed: { row: DeviceRow; why: unknown }[] = [];
  const tally = newTally();
  for (const row of rows) await countOne(tally, () => write(row)).catch((why: unknown) => failed.push({ row, why }));
  if (rows.length > 1) toastSettledSummary(tally, what);
  const again = (x: typeof failed) =>
    void eachOf(
      x.map((f) => f.row),
      write,
      by,
    ).catch(refused);
  // All failed: the caller says why where it was asked (the confirm, or a toast), unless the store has.
  if (failed.length && failed.length === rows.length) {
    tellFailedRows(store, 'device.revoke', { failed, again });
    throw (failed.find((f) => !wasSaid(f.why)) ?? failed[0])?.why;
  }
  sayFailedRows(store, 'device.revoke', {
    failed,
    again,
    line: ([first, ...more]) =>
      `${more.length ? `${more.length + 1} of ${rows.length}` : first.row.name} not ${what}: ${failedLine('', first.why).slice(2)}`,
  });
}

/** A popover at the pressed control; a row's context menu has none, so it asks in the centred window. */
const askAt = (anchor: HTMLElement | null, options: Parameters<typeof confirm>[0]) =>
  anchor ? confirmAt(anchor, options) : confirm(options);

export function confirmRevoke({
  anchor,
  rows,
  revoke,
  store,
  done,
}: {
  anchor: HTMLElement | null;
  rows: DeviceRow[];
  revoke: (id: string) => Promise<unknown>;
  store: Store;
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
      await eachOf(order, (r) => revoke(r.id), { what: 'removed', store });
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
    <span data-agent-device className="flex flex-col gap-0.5 px-1 text-xs">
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
