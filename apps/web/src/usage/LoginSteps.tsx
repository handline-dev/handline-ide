// Adding an account in two numbered steps: open the login page, then paste its code (Claude) or type the shown code there (Codex, GitHub).
import { useKept } from '@handline/app-react';
import { useAccounts, useGithub, useWrite, why } from '@handline/app-data';
import { Check, ExternalLink } from 'lucide-react';
import { useEffect, useRef, useState, type ReactNode } from 'react';
import { CopyButton } from '#src/chat/MessageActions.tsx';
import { Button } from '#src/ui/Button.tsx';
import { Input } from '#src/ui/Field.tsx';
import { ModalFrame, openModal, type Close } from '#src/ui/modal.tsx';
import { PlacementAsk } from '#src/usage/Placement.tsx';

type Started = { url: string; login_id: string; device_code?: string };

/** An AI account's login, started with account.login: the dialog closes once the login ends. */
export function openAccountSteps(title: string, account: string, started: Started) {
  window.open(started.url, '_blank', 'noopener,noreferrer');
  void openModal<true>((close) => <AccountSteps title={title} account={account} started={started} close={close} />);
}

/** A GitHub connection, started with github.connect: the dialog closes once github.list says the login ended. */
export function openGithubSteps(title: string, started: Started) {
  window.open(started.url, '_blank', 'noopener,noreferrer');
  void openModal<true>((close) => <GithubSteps title={title} started={started} close={close} />);
}

type EndState = 'waiting' | 'code_sent' | 'done' | 'failed' | 'cancelled' | undefined;

/** Closes the dialog once the login is done or cancelled; a failed one stays, to say why. Closed while the login runs, it ends the login.
 * `stay`: a done login that leaves the dialog open, for the placement ask. */
function useLoginEnd(state: EndState, close: Close<true>, { cancel, stay = false }: { cancel: () => void; stay?: boolean }) {
  const now = useRef({ state, cancel });
  useEffect(() => {
    now.current = { state, cancel };
  });
  useEffect(
    () => () => {
      const { state: last, cancel: end } = now.current;
      if (last !== 'done' && last !== 'failed' && last !== 'cancelled') end();
    },
    [],
  );
  useEffect(() => {
    if ((state === 'done' && !stay) || state === 'cancelled') close(true);
  }, [state, close, stay]);
}

function AccountSteps({ title, account, started, close }: { title: string; account: string; started: Started; close: Close<true> }) {
  const sendCode = useWrite('account.login_code', account);
  const cancel = useWrite('account.login_cancel', account);
  const added = useAccounts().data?.accounts.find((x) => x.name === account);
  const row = added?.login;
  const login = row?.login_id === started.login_id ? row : undefined;
  // Asked once the login ends, while the account's person has no placement of their own; kept up until they answer.
  const [asking, setAsking] = useState(false);
  const ask = asking || (login?.state === 'done' && !!added?.placement_ask);
  if (ask && !asking) setAsking(true);
  useLoginEnd(login?.state, close, { cancel: () => cancel.mutate({ login_id: started.login_id }), stay: ask });
  const [code, setCode] = useKept('login:code', '');
  if (ask) return <PlacementAsk title={title} account={account} close={() => close(true)} />;
  const failed = login?.state === 'failed';
  const error = failed ? `Login failed: ${login.reason ?? ''}` : why(sendCode.error);
  if (started.device_code)
    return (
      <Steps title={title} url={started.url} close={close} error={error} add={{ busy: !failed, disabled: failed }}>
        <Shown code={started.device_code} />
      </Steps>
    );
  const busy = sendCode.isPending || login?.state === 'code_sent';
  const submit = () => {
    if (code.trim() && !busy && !failed) sendCode.mutate({ login_id: started.login_id, code: code.trim() });
  };
  return (
    <Steps
      title={title}
      url={started.url}
      close={close}
      step2="Paste the code"
      error={error}
      add={{ busy, disabled: failed || !code.trim(), onClick: submit }}
    >
      <Input
        autoFocus
        aria-label="Code"
        autoComplete="off"
        value={code}
        disabled={busy || failed}
        onChange={(e) => setCode(e.target.value)}
        onKeyDown={(e) => e.key === 'Enter' && submit()}
      />
    </Steps>
  );
}

function GithubSteps({ title, started, close }: { title: string; started: Started; close: Close<true> }) {
  const cancel = useWrite('github.connect_cancel');
  const row = useGithub().data?.login;
  const login = row?.login_id === started.login_id ? row : undefined;
  useLoginEnd(login?.state, close, { cancel: () => cancel.mutate({ login_id: started.login_id }) });
  const failed = login?.state === 'failed';
  return (
    <Steps
      title={title}
      url={started.url}
      close={close}
      error={failed ? `Login failed: ${login.reason ?? ''}` : undefined}
      add={{ busy: !failed, disabled: failed }}
    >
      <Shown code={started.device_code ?? ''} />
    </Steps>
  );
}

function Shown({ code }: { code: string }) {
  return (
    <div className="flex items-center gap-2">
      <output className="select-all font-mono text-lg tracking-widest text-fg">{code}</output>
      <CopyButton text={code} name="the code" />
    </div>
  );
}

/** A code shown here is typed on the page, so Add account only waits, busy, for that login to end. */
function Steps({
  title,
  url,
  close,
  step2 = 'Enter the code',
  error,
  add,
  children,
}: {
  title: string;
  url: string;
  close: Close<true>;
  step2?: string;
  error?: string;
  add: { disabled: boolean; busy: boolean; onClick?: () => void };
  children: ReactNode;
}) {
  return (
    <ModalFrame
      title={title}
      size="sm"
      footer={
        <>
          <Button onClick={() => close()}>Cancel</Button>
          <Button variant="primary" icon={<Check />} disabled={add.disabled} busy={add.busy} onClick={add.onClick}>
            Add account
          </Button>
        </>
      }
    >
      <ol className="flex flex-col gap-4">
        <Step n={1} label="Open the login page">
          <a className="inline-flex items-center gap-1.5 text-sm text-accent" href={url} target="_blank" rel="noreferrer">
            <ExternalLink size={14} />
            {new URL(url).host}
          </a>
        </Step>
        <Step n={2} label={step2}>
          {children}
          {error && <p className="text-sm text-danger">{error}</p>}
        </Step>
      </ol>
    </ModalFrame>
  );
}

function Step({ n, label, children }: { n: number; label: string; children: ReactNode }) {
  return (
    <li className="flex gap-3">
      <span className="flex size-6 shrink-0 items-center justify-center rounded-full border border-border text-xs text-muted">{n}</span>
      <div className="flex min-w-0 flex-1 flex-col gap-2">
        <span className="text-sm text-fg">{label}</span>
        {children}
      </div>
    </li>
  );
}
