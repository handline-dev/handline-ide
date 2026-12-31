// Taking tasks over from an offline device: the dialog that picks where they go on, the same from Requests, a chat and a task.
import { pickable, startsOver, useTakeOver, type RunOn, type Waits } from '@handline/app-data';
import { count } from '@handline/app-core/shared';
import { ArrowLeftRight, ChevronDown } from 'lucide-react';
import { useDevices } from '#src/settings/data/devices.ts';
import { Button } from '#src/ui/Button.tsx';
import { FailureCard } from '#src/ui/FailureCard.tsx';
import { Menu, MenuItem, MenuSeparator } from '#src/ui/Menu.tsx';
import { DeviceChoice, NotLoggedIn } from '#src/tools/DeviceChoice.tsx';
import { Spinner } from '#src/ui/Loading.tsx';
import { ModalFrame, openModal, type Close } from '#src/ui/modal.tsx';

export function openTakeOver(tasks: Waits) {
  // The dialog stays while the moves run: a refusal is said nowhere else.
  let moving = false;
  const setMoving = (now: boolean) => void (moving = now);
  return openModal<void>((close) => <TakeOver tasks={tasks} setMoving={setMoving} close={close} />, { canClose: () => !moving });
}

function TakeOver({ tasks, setMoving, close }: { tasks: Waits; setMoving: (now: boolean) => void; close: Close<void> }) {
  const t = useTakeOver(tasks);
  const here = useDevices().rows.find((r) => r.here)?.node?.id;
  const go = () => {
    setMoving(true);
    void t.go().then((refusal) => {
      setMoving(false);
      if (!refusal) close();
    });
  };
  return (
    <ModalFrame
      title={`Take over ${count(t.count, 'task')} from ${t.device}?`}
      onClose={() => close()}
      error={t.refusal ? { line: t.refusal } : null}
      footer={
        <Button variant="primary" icon={<ArrowLeftRight />} busy={t.busy} disabled={!t.picked} onClick={go}>
          Take over
        </Button>
      }
    >
      {t.choices && pickable(t.choices).length > 0 && <Pick choices={t.choices} picked={t.picked} pick={t.pick} here={here} />}
      {!t.choices &&
        (t.failed ? (
          <FailureCard failure={{ line: 'Could not read the devices' }} actions={<Button onClick={t.retry}>Retry</Button>} />
        ) : (
          <Spinner size={14} className="text-muted" label="Loading" />
        ))}
      {t.choices && pickable(t.choices).length === 0 && <p className="text-muted">No device can take it now</p>}
      <p className="pt-3 text-muted">{startsOver(t.device)}</p>
    </ModalFrame>
  );
}

function Pick({
  choices,
  picked,
  pick,
  here,
}: {
  choices: RunOn['shared'];
  picked: string | undefined;
  pick: (to: string) => void;
  here: string | undefined;
}) {
  const item = (c: RunOn['shared'][number]) => (
    <MenuItem key={c.to} checked={c.to === picked} disabled={!!c.unavailable} dimsItself={!!c.unavailable} onClick={() => pick(c.to)}>
      <DeviceChoice choice={c} here={c.to === here} />
    </MenuItem>
  );
  // "Any shared device" and the shared ones, then the reader's own, as the Run on menu lists them.
  const isShared = (c: RunOn['shared'][number]) => c.shared || c.to === 'shared';
  const shared = choices.filter(isShared);
  const chosen = choices.find((c) => c.to === picked);
  const own = choices.filter((c) => !isShared(c));
  return (
    <div className="flex h-9 items-center justify-between gap-3">
      <span className="shrink-0 text-muted">Run on</span>
      <Menu
        align="end"
        trigger={
          <button
            type="button"
            className="-mr-2 flex h-8 min-w-0 items-center gap-1.5 rounded-md px-2 text-fg outline-none hover:bg-hover data-[popup-open]:bg-hover"
          >
            {chosen ? <span className="truncate">{chosen.title}</span> : <span className="text-muted">Pick a device</span>}
            {chosen?.loginMissing && <NotLoggedIn />}
            <ChevronDown size={14} className="shrink-0 text-muted" />
          </button>
        }
      >
        {shared.map(item)}
        {shared.length > 0 && own.length > 0 && <MenuSeparator />}
        {own.map(item)}
      </Menu>
    </div>
  );
}
