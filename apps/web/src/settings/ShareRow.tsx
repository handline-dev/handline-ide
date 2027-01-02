// A Mac's Share on its page: its own person's switch, and under it where the owners' approval stands; everyone else reads the same.
import { useNameOf } from '@handline/app-data';
import { useHello } from '@handline/app-react';
import { clockOrDay, clockTime, day } from '@handline/app-core/shared';
import { Clock } from 'lucide-react';
import type { ReactNode } from 'react';
import type { DeviceRow } from '#src/settings/data/devices.ts';
import { Row } from '#src/settings/RegistryRow.tsx';
import { useShare } from '#src/settings/data/share.ts';
import { openShareAsk } from '#src/requests/shareAsk.ts';
import { ThisMacMode } from '#src/settings/ThisMacMode.tsx';
import { Button } from '#src/ui/Button.tsx';
import { Toggle } from '#src/ui/Toggle.tsx';

/** Where an ask stands while no owner has answered it. */
export function ShareWaiting({ words = 'Waiting for an owner to approve' }: { words?: string }) {
  return (
    <span className="flex items-center gap-1.5">
      <Clock size={12} />
      {words} · not shared yet
    </span>
  );
}

export function ShareRow({ row }: { row: DeviceRow }) {
  const { on, approval, disabled, turn } = useShare(row);
  const hello = useHello();
  const nameOf = useNameOf();
  const first = (key: string) => nameOf(key).split(' ')[0];
  const by = approval && (approval.by === hello?.caller.key ? 'you' : first(approval.by));
  const waiting = approval?.state === 'waiting';
  let note: ReactNode;
  if (waiting) note = <ShareWaiting words={row.mine ? undefined : `${first(approval.by)} asks to share it`} />;
  else if (approval?.state === 'approved') note = `Approved by ${by} · ${day(approval.at)}, ${clockTime(approval.at)}`;
  else if (approval) note = `${by === 'you' ? 'You' : by} did not approve · ${clockOrDay(approval.at)}`;
  let control: ReactNode = null;
  if (row.mine) control = <Toggle label={`Share ${row.name}`} on={on} disabled={disabled} onChange={turn} />;
  else if (waiting && hello?.role === 'owner') control = <Button onClick={() => openShareAsk(row.id)}>Review</Button>;
  else if (!approval) control = <span className="text-muted">{on ? 'On' : 'Off'}</span>;
  return (
    <>
      {row.here && row.mine && <ThisMacMode page />}
      <Row label="Share this Mac" note={note}>
        {control}
      </Row>
    </>
  );
}
