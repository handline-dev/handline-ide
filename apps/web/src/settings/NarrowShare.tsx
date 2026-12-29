/* eslint-disable handline/copy -- the approved words of the ask, which the design writes as a sentence */
// Narrowing a machine's Share while people's sessions still run on it: one ask, let them finish or stop them now.
import { useNameOf, useWrite } from '@handline/app-data';
import { useStore } from '@handline/app-react';
import { useState } from 'react';
import { Button } from '#src/ui/Button.tsx';
import { ModalFrame, openModal, type Close } from '#src/ui/modal.tsx';

type Share = 'off' | 'team' | 'people';
type Session = { agent: string; person: string };
export type Choice = 'finish' | 'stop';

/** Turning a Share off takes every other person's right to run away; narrowing to named people needs the names, which this row does not pick. */
export const narrows = (from: Share, to: Share) => to === 'off' && from !== 'off';

/** `web and api`, `web, api and docs`. */
const listed = (names: string[]) => (names.length < 2 ? names.join('') : `${names.slice(0, -1).join(', ')} and ${names[names.length - 1]}`);

function Ask({ device, sessions, close }: { device: string; sessions: Session[]; close: Close<Choice> }) {
  const nameOf = useNameOf();
  const people = [...new Set(sessions.map((s) => s.person))].map((p) => nameOf(p).split(' ')[0]);
  const count = sessions.length;
  const lead = people.length === 1 ? people[0] : listed(people);
  const verb = people.length === 1 ? 'has' : 'have';
  return (
    <ModalFrame
      title={`Stop sharing ${device}?`}
      onClose={() => close()}
      footer={
        <>
          <Button onClick={() => close('stop')}>Stop them now</Button>
          <Button variant="primary" icon={null} onClick={() => close('finish')}>
            Let them finish
          </Button>
        </>
      }
    >
      <p>
        {lead} {verb} {count === 1 ? '1 session' : `${count} sessions`} running here:{' '}
        <span className="text-fg">{listed([...new Set(sessions.map((s) => nameOf(s.agent).split(' · ')[0]))])}</span>. Stopping them keeps
        what they have committed.
      </p>
    </ModalFrame>
  );
}

/** Narrows a Share: writes it at once when no session is left running for people it no longer allows, else asks first.
 * Resolves false when the person closed the ask (the Share stays as it was). */
export function useNarrowShare(node: string, device: string) {
  const store = useStore();
  const stop = useWrite('node.sessions.stop');
  const [busy, setBusy] = useState(false);
  const narrow = async (share: Share, write: () => Promise<unknown>): Promise<boolean> => {
    setBusy(true);
    try {
      const { sessions } = await store.client.call('node.unshared_preview', { node, share });
      if (sessions.length === 0) {
        await write();
        return true;
      }
      const choice = await openModal<Choice>((close) => <Ask device={device} sessions={sessions} close={close} />);
      if (!choice) return false;
      await write();
      if (choice === 'stop') await stop.mutateAsync({ node, agents: sessions.map((s) => s.agent) });
      return true;
    } finally {
      setBusy(false);
    }
  };
  return { narrow, busy };
}
