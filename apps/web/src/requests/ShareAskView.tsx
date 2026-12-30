// The detail of an ask to share a device: who asks and what it means; answered, how it ended.
import { useNameOf, useRead } from '@handline/app-data';
import { useHello } from '@handline/app-react';
import { Check, Laptop, X } from 'lucide-react';
import { DetailHeader } from '#src/requests/DetailHeader.tsx';
import { ShareAnswers, ShareAskWords } from '#src/requests/ShareAskBody.tsx';
import { Ended } from '#src/ui/Ended.tsx';

export function ShareAskView({ device }: { device: string }) {
  const row = useRead('devices.list', {}).data?.devices.find((d) => d.id === device);
  const hello = useHello();
  const nameOf = useNameOf();
  const approval = row?.share_approval;
  if (!row || !approval) return <p className="m-auto text-sm text-muted">No longer asked</p>;
  const waiting = approval.state === 'waiting';
  const approved = approval.state === 'approved';
  const by = approval.by === hello?.caller.key ? 'you' : nameOf(approval.by).split(' ')[0];
  return (
    <div className="flex min-h-0 flex-1 flex-col gap-5 overflow-y-auto p-6">
      <DetailHeader
        icon={<Laptop size={16} className="text-warning-text" />}
        title={`Share ${row.name}`}
        asker={waiting ? approval.by : row.person}
        at={approval.at}
        actions={waiting && <ShareAnswers device={device} />}
        end={
          !waiting && (
            <Ended icon={approved ? Check : X} ok={approved} said={`${approved ? 'Approved' : 'Refused'} by ${by}`} at={approval.at} />
          )
        }
      />
      <ShareAskWords device={device} name={row.name} />
    </div>
  );
}
