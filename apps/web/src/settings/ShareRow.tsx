// A Mac's Share on its page: its own person's switch, and under it where the owners' approval stands; everyone else reads the same.
import { useNameOf, useRead } from '@handline/app-data';
import { useHello } from '@handline/app-react';
import { clockOrDay, clockTime, day } from '@handline/app-core/shared';
import { Clock } from 'lucide-react';
import type { ReactNode } from 'react';
import type { DeviceRow } from '#src/settings/data/devices.ts';
import { OwnTasksRow } from '#src/settings/OwnTasksRow.tsx';
import { Row } from '#src/settings/RegistryRow.tsx';
import { askShare } from '#src/settings/ShareWindow.tsx';
import { useSetOne } from '#src/settings/data/setOne.ts';
import { refused } from '#src/settings/DeviceControls.tsx';
import { openShareAsk } from '#src/requests/shareAsk.ts';
import { Button } from '#src/ui/Button.tsx';
import { Toggle } from '#src/ui/Toggle.tsx';

export function ShareRow({ row }: { row: DeviceRow }) {
  const node = row.node!.id;
  const item = useRead('settings.list', { device: node }).data?.settings.find((s) => s.key === 'share');
  const approval = useRead('devices.list', {}).data?.devices.find((d) => d.id === row.id)?.share_approval;
  const hello = useHello();
  const nameOf = useNameOf();
  const set = useSetOne(node);
  const on = (item?.value ?? item?.default ?? 'off') !== 'off';
  const first = (key: string) => nameOf(key).split(' ')[0];
  const by = approval && (approval.by === hello?.caller.key ? 'you' : first(approval.by));
  const waiting = approval?.state === 'waiting';
  // An ask not yet answered has copied nothing: taking it back needs no window.
  const turn = (next: boolean) =>
    !next && waiting ? void set.setAsync('share', 'off', { device: node }).catch(refused) : void askShare(row.id, { on: next });
  let note: ReactNode;
  if (waiting) {
    const words = row.mine ? 'Waiting for an owner to approve' : `${first(approval.by)} asks to share it`;
    note = (
      <span className="flex items-center gap-1.5">
        <Clock size={12} />
        {words} · not shared yet
      </span>
    );
  } else if (approval?.state === 'approved') note = `Approved by ${by} · ${day(approval.at)}, ${clockTime(approval.at)}`;
  else if (approval) note = `${by === 'you' ? 'You' : by} did not approve · ${clockOrDay(approval.at)}`;
  let control: ReactNode = null;
  if (row.mine) control = <Toggle label={`Share ${row.name}`} on={on} disabled={!item || set.isPending} onChange={turn} />;
  else if (waiting && hello?.role === 'owner') control = <Button onClick={() => openShareAsk(row.id)}>Review</Button>;
  else if (!approval) control = <span className="text-muted">{on ? 'On' : 'Off'}</span>;
  return (
    <>
      <Row label="Share this Mac" note={note}>
        {control}
      </Row>
      <OwnTasksRow row={row} />
    </>
  );
}
