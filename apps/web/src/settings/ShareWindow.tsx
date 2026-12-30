/* eslint-disable handline/copy -- the approved words of the windows, which the design writes as sentences */
// The centre window every turn of a Mac's Share asks in first: what it copies or deletes, one button for it, closed by its X.
import { useNameOf, useUnsharedPreview, useWrite } from '@handline/app-data';
import { useHello } from '@handline/app-react';
import { ArrowLeftRight, Check } from 'lucide-react';
import { useEffect, useState } from 'react';
import { Points } from '#src/requests/Points.tsx';
import { useDataStatus } from '#src/settings/data/dataStatus.ts';
import { useDevices } from '#src/settings/data/devices.ts';
import { useSetOne } from '#src/settings/data/setOne.ts';
import { offOf, type Off } from '#src/settings/data/shareOff.ts';
import { Button, useAction } from '#src/ui/Button.tsx';
import { failureOf } from '#src/ui/toastFailed.ts';
import type { Failure } from '#src/ui/FailureCard.tsx';
import { Spinner } from '#src/ui/Loading.tsx';
import { ModalFrame, openModal, type Close } from '#src/ui/modal.tsx';

type Session = { agent: string; person: string };

/** Asks before the Share of the device `id` turns to `on`; nothing changes unless the window's button is pressed. */
export const askShare = (id: string, { on }: { on: boolean }) =>
  openModal<void>((close) => (on ? <OnWindow id={id} close={close} /> : <OffWindow id={id} close={close} />));

const useShareOf = (id: string) => {
  const { rows } = useDevices();
  const row = rows.find((r) => r.id === id);
  return { rows, row, set: useSetOne(row?.node?.id) };
};

function OnWindow({ id, close }: { id: string; close: Close<void> }) {
  const { row, set } = useShareOf(id);
  const owner = useHello()?.role === 'owner';
  const call = useAction({ inline: true });
  if (!row?.node) return null;
  const device = row.node.id;
  const share = () => void call.go(() => set.setAsync('share', 'team', { device })).then((ok) => ok && close());
  return (
    <ModalFrame
      title={owner ? `Share ${row.name}?` : `Ask to share ${row.name}?`}
      onClose={() => close()}
      error={call.error}
      footer={
        <Button variant="primary" icon={<Check />} busy={call.busy} onClick={share}>
          {owner ? 'Share' : 'Ask'}
        </Button>
      }
    >
      <div className="pb-1">
        <Points lead={owner ? undefined : 'Once an owner approves:'}>
          {row.master ? (
            <>
              <li>Teammates&apos; agents can run on it too</li>
              <li>It already keeps the team&apos;s tasks and chats</li>
            </>
          ) : (
            <>
              <li>It keeps a copy of everyone&apos;s chats and the team&apos;s data</li>
              <li>It runs the team&apos;s work</li>
            </>
          )}
        </Points>
      </div>
    </ModalFrame>
  );
}

/** Other people's sessions still running there, read once as the window opens: null until then, and with why when the read failed. */
function useLeftRunning(node: string | undefined) {
  const preview = useUnsharedPreview();
  const [read, setRead] = useState<{ sessions: Session[] | null; error: Failure | null }>({ sessions: null, error: null });
  useEffect(() => {
    if (!node) return;
    let live = true;
    void preview({ node, share: 'off' }).then(
      (r) => live && setRead({ sessions: r.sessions, error: null }),
      (e: unknown) => live && setRead({ sessions: null, error: failureOf(e) }),
    );
    return () => {
      live = false;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps -- asked once for the machine the window is about
  }, [node]);
  return read;
}

/** `web and api`, `web, api and docs`. */
const listed = (names: string[]) => (names.length < 2 ? names.join('') : `${names.slice(0, -1).join(', ')} and ${names.at(-1)}`);

/** Whose sessions still run there, as one more point of the list. */
function Running({ sessions }: { sessions: Session[] }) {
  const nameOf = useNameOf();
  const people = [...new Set(sessions.map((s) => s.person))].map((p) => nameOf(p).split(' ')[0]);
  return (
    <li>
      {listed(people)} {people.length === 1 ? 'has' : 'have'} {sessions.length === 1 ? '1 session' : `${sessions.length} sessions`} running
      here: {listed([...new Set(sessions.map((s) => nameOf(s.agent).split(' · ')[0]))])}. Stopping them keeps what they have committed
    </li>
  );
}

/** A list of what happens, or the one line that says why nothing can. */
function offWords(off: Off, name: string): string | string[] {
  if (off.kind === 'move') return [`The team's data moves to ${off.to.name} first`, `The copy on ${name} is then deleted`];
  if (off.kind === 'blocked') return off.why === 'update' ? `${off.on.name} needs an update first` : `${off.on.name} has no fresh copy yet`;
  if (off.kind === 'plain') return ["Its copy of everyone's chats and the team's data is deleted", "It stops running the team's work"];
  const keeps = ["It stops running the team's work", "It still keeps the team's tasks and chats"];
  return off.kind === 'stays' ? [...keeps, 'No other device has a copy'] : keeps;
}

function OffWords({ off, name, sessions }: { off: Off; name: string; sessions: Session[] }) {
  const words = offWords(off, name);
  if (typeof words === 'string') return <p className="pb-1 text-sm">{words}</p>;
  return (
    <div className="pb-1">
      <Points>
        {words.map((w) => (
          <li key={w}>{w}</li>
        ))}
        {sessions.length > 0 && <Running sessions={sessions} />}
      </Points>
    </div>
  );
}

function OffFooter({ off, running, busy, press }: { off: Off; running: boolean; busy: boolean; press: (stopNow: boolean) => void }) {
  const [stopping, setStopping] = useState(false);
  const turn = (stopNow: boolean) => {
    setStopping(stopNow);
    press(stopNow);
  };
  const moves = off.kind === 'move';
  if (!running)
    return (
      <Button variant="primary" icon={moves ? <ArrowLeftRight /> : <Check />} busy={busy} onClick={() => turn(false)}>
        {moves ? 'Move and stop sharing' : 'Stop sharing'}
      </Button>
    );
  return (
    <>
      <Button busy={busy && stopping} disabled={busy} onClick={() => turn(true)}>
        Stop them now
      </Button>
      <Button variant="primary" icon={null} busy={busy && !stopping} disabled={busy} onClick={() => turn(false)}>
        Let them finish
      </Button>
    </>
  );
}

function OffWindow({ id, close }: { id: string; close: Close<void> }) {
  const { rows, row, set } = useShareOf(id);
  const { status } = useDataStatus();
  const move = useWrite('device.make_master');
  const stop = useWrite('node.sessions.stop');
  const left = useLeftRunning(row?.node?.id);
  const call = useAction({ inline: true });
  if (!row?.node) return null;
  const device = row.node.id;
  const off = status && offOf(row, rows, status.chats);
  const sessions = left.sessions;
  const turnOff = (stopNow: boolean) =>
    void call
      .go(async () => {
        const stopThem = () => stop.mutateAsync({ node: device, agents: sessions!.map((s) => s.agent) });
        if (off!.kind !== 'move') {
          await set.setAsync('share', 'off', { device });
          if (stopNow) await stopThem();
          return;
        }
        // Before the move: a computer handing the data over takes no call, and a second press could not move it again.
        if (stopNow) await stopThem();
        await move.mutateAsync({ device: off!.to.id, stop_sharing: true });
      })
      .then((ok) => ok && close());
  const ready = off && sessions && off.kind !== 'blocked';
  return (
    <ModalFrame
      title={`Stop sharing ${row.name}?`}
      onClose={() => close()}
      error={call.error ?? left.error}
      footer={ready ? <OffFooter off={off} running={sessions.length > 0} busy={call.busy} press={turnOff} /> : undefined}
    >
      {off && <OffWords off={off} name={row.name} sessions={sessions ?? []} />}
      {(!off || (!sessions && !left.error)) && <Spinner size={14} className="text-muted" label="Loading" />}
    </ModalFrame>
  );
}
