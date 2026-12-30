/* eslint-disable handline/copy -- the approved words of the ask, which the design writes as sentences */
// What approving a shared device means, and its two answers: the same in the window that opens by itself and in Requests.
import { useNameOf, useWrite } from '@handline/app-data';
import { Check, X } from 'lucide-react';
import { Points } from '#src/requests/Points.tsx';
import { useDevices } from '#src/settings/data/devices.ts';
import { Button } from '#src/ui/Button.tsx';
import { toastFailed } from '#src/ui/toastFailed.ts';

export function ShareAskWords({ device, name }: { device: string; name: string }) {
  const nameOf = useNameOf();
  const row = useDevices().rows.find((r) => r.id === device);
  const keeps = row?.master;
  const reader = row?.person ? nameOf(row.person).split(' ')[0] : name;
  if (keeps)
    return (
      <Points>
        <li>Teammates&apos; agents can run on {name} too</li>
        <li>It already keeps the team&apos;s tasks and chats</li>
      </Points>
    );
  return (
    <Points>
      <li>It keeps a copy of everyone&apos;s chats and the team&apos;s data</li>
      <li>{reader} can read that copy</li>
      <li>It runs the team&apos;s work</li>
    </Points>
  );
}

export function ShareAnswers({ device, answered }: { device: string; answered?: () => void }) {
  const decide = useWrite('device.share_decide');
  const answer = (approve: boolean) =>
    void decide
      .mutateAsync({ device, approve })
      .then(() => answered?.())
      .catch((e: unknown) => toastFailed('Not answered', e));
  const pressed = decide.variables?.approve;
  return (
    <>
      <Button icon={<X />} disabled={decide.isPending} busy={decide.isPending && pressed === false} onClick={() => answer(false)}>
        Deny
      </Button>
      <Button
        variant="primary"
        icon={<Check />}
        disabled={decide.isPending}
        busy={decide.isPending && pressed === true}
        onClick={() => answer(true)}
      >
        Approve
      </Button>
    </>
  );
}
