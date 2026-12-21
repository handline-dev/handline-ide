// The code step every login shares, on this Mac or another machine: the login page opens in the browser and a modal takes its code.
import { useKept } from '@handline/app-react';
import { loginRunning } from '@handline/app-core/usage';
import { useAccounts, useWrite, why } from '@handline/app-data';
import { Check } from 'lucide-react';
import { useEffect, useRef, useState } from 'react';
import { Button } from '#src/ui/Button.tsx';
import { Field, Input } from '#src/ui/Field.tsx';
import { ModalFrame, openModal, type Close } from '#src/ui/modal.tsx';
import { openAccountSteps } from '#src/usage/LoginSteps.tsx';
import { PlacementAsk } from '#src/usage/Placement.tsx';

type Started = { url: string; login_id: string; device_code?: string };

/** Opens a started login's page and its code modal; one with a device code (Codex) shows that code, to type on the page. Esc ends the
 * login as Cancel does; a sent code or a login that ended closes it. */
export function openLoginCode(name: string, started: Started) {
  if (started.device_code) return openAccountSteps('Log in to Codex', name, started);
  const { url, login_id } = started;
  window.open(url, '_blank', 'noopener,noreferrer');
  void openModal<true>((close) => <CodeModal name={name} loginId={login_id} url={url} close={close} />);
}

function CodeModal({ name, loginId, url, close }: { name: string; loginId: string; url: string; close: Close<true> }) {
  const sendCode = useWrite('account.login_code', name);
  const cancel = useWrite('account.login_cancel', name);
  const finished = useRef(false);
  const cancelLogin = useRef(() => cancel.mutate({ login_id: loginId }));
  // Closed any way but a sent code or an ended login (Esc, Cancel): the login ends too.
  useEffect(() => () => void (finished.current || cancelLogin.current()), []);
  const [code, setCode] = useKept('login:code', '');
  const a = useAccounts().data?.accounts.find((x) => x.name === name);
  const ended = a?.login?.login_id === loginId && !loginRunning(a);
  // The account's person still to say how their agents are placed: the dialog stays past the code, and asks once the login is done.
  const placing = !!a?.placement_ask;
  const [asking, setAsking] = useState(false);
  const ask = asking || (ended && a?.login?.state === 'done' && placing);
  if (ask && !asking) setAsking(true);
  useEffect(() => {
    if (!ended) return;
    finished.current = true;
    if (!ask) close(true);
  }, [ended, ask, close]);
  const submit = () => {
    if (!code.trim()) return;
    sendCode.mutate(
      { login_id: loginId, code: code.trim() },
      {
        onSuccess: () => {
          if (placing) return;
          finished.current = true;
          close(true);
        },
      },
    );
  };
  const title = `Log in to ${a?.label ?? name}`;
  if (ask) return <PlacementAsk title={title} account={name} close={() => close(true)} />;
  return (
    <ModalFrame
      title={title}
      description={
        <>
          Finish in the opened browser tab{a?.email ? ` as ${a.email}` : ''}, then paste its code{' '}
          <a className="text-accent" href={url} target="_blank" rel="noreferrer">
            Open the login page again
          </a>
        </>
      }
      size="sm"
      footer={
        <>
          <Button onClick={() => close()}>Cancel</Button>
          <Button
            variant="primary"
            icon={<Check />}
            disabled={!code.trim()}
            busy={sendCode.isPending || (sendCode.isSuccess && !ended)}
            onClick={submit}
          >
            Submit
          </Button>
        </>
      }
    >
      <Field label="Code" error={why(sendCode.error)}>
        <Input
          autoFocus
          autoComplete="off"
          value={code}
          disabled={sendCode.isPending || sendCode.isSuccess}
          onChange={(e) => setCode(e.target.value)}
          onKeyDown={(e) => e.key === 'Enter' && submit()}
        />
      </Field>
    </ModalFrame>
  );
}
