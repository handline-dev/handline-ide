/* eslint-disable handline/copy -- the words of the window, written as sentences */
// The centre window a move of the tasks and chats asks in first, closed by its X.
import { ArrowLeftRight } from 'lucide-react';
import { Points } from '#src/requests/Points.tsx';
import { useDevices } from '#src/settings/data/devices.ts';
import { Button, useAction } from '#src/ui/Button.tsx';
import { ModalFrame, openModal, type Close } from '#src/ui/modal.tsx';

/** Asks before the tasks and chats move to the device `id`. */
export const askMove = (id: string) => openModal<void>((close) => <MoveWindow id={id} close={close} />);

function MoveWindow({ id, close }: { id: string; close: Close<void> }) {
  const q = useDevices();
  const row = q.rows.find((r) => r.id === id);
  const keeper = q.rows.find((r) => r.master);
  const call = useAction({ inline: true });
  if (!row || !keeper) return null;
  const move = () => void call.go(() => q.makeMaster(row)).then((ok) => ok && close());
  return (
    <ModalFrame
      title={`Move to ${row.name}?`}
      onClose={() => close()}
      error={call.error}
      footer={
        <Button variant="primary" icon={<ArrowLeftRight />} busy={call.busy} onClick={move}>
          Move
        </Button>
      }
    >
      <div className="pb-1">
        <Points>
          <li>The team&apos;s tasks and chats move to {row.name}</li>
          <li>{keeper.node?.shared ? `${keeper.name} keeps a copy` : `The copy on ${keeper.name} is then deleted`}</li>
        </Points>
      </div>
    </ModalFrame>
  );
}
