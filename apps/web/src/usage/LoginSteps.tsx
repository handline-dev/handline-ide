// Every login in one dialog of two numbered steps: open the login page, then paste its code (Claude) or type the shown code there (Codex,
// GitHub).
import { useKept } from '@handline/app-react';
import { useAccounts, useGithub, useRead, useWrite, why } from '@handline/app-data';
import { Check, ExternalLink } from 'lucide-react';
import { useEffect, useRef, useState, type ReactNode } from 'react';
import { CopyButton } from '#src/chat/MessageActions.tsx';
import { useMachines } from '#src/connection/PlaceWord.tsx';
import { Button } from '#src/ui/Button.tsx';
import { Input } from '#src/ui/Field.tsx';
import { Spinner } from '#src/ui/Loading.tsx';
import { ModalFrame, openModal, type Close } from '#src/ui/modal.tsx';
import { PlacementAsk } from '#src/usage/Placement.tsx';

type Started = { url: string; login_id: string; device_code?: string };

const VENDOR_NAME: Record<string, string> = { claude: 'Claude', codex: 'Codex' };
export const addTitle = (vendor: string) => `Add your ${VENDOR_NAME[vendor] ?? vendor} account`;

/** `adding`: the title when the account is new; one that exists is named in it. `machine`: the node the login runs on, the daemon's own
 *  when left out; the title names it when it is another device. */
type AccountLogin = { account: string; started: Started; adding?: string; machine?: string };

/** An AI account's login, started with account.login: the dialog closes once the login ends. */
export function openAccountSteps(login: AccountLogin) {
  window.open(login.started.url, '_blank', 'noopener,noreferrer');
  void openModal<true>((close) => <AccountSteps {...login} close={close} />);
}

/** A GitHub connection, started with github.connect: the dialog closes once github.list says the login ended. */
export function openGithubSteps({ started, machine }: { started: Started; machine?: string }) {
  window.open(started.url, '_blank', 'noopener,noreferrer');
  void openModal<true>((close) => <GithubSteps started={started} machine={machine} close={close} />);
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

/** ` on <device>` for a login that runs on another device than the app; nothing on the app's own. */
function useOnDevice(machine?: string): string {
  const machines = useMachines();
  const nodes = useRead('node.status', {}).data?.nodes;
  const at = nodes?.find((n) => (machine ? n.id === machine : n.self));
  return at && !machines.self(at.id) ? ` on ${at.name}` : '';
}

function AccountSteps({ account, started, adding, machine, close }: AccountLogin & { close: Close<true> }) {
  const sendCode = useWrite('account.login_code', account);
  const cancel = useWrite('account.login_cancel', account);
  const added = useAccounts().data?.accounts.find((x) => x.name === account);
  const title = (adding ?? `Log in to ${added?.label ?? account}`) + useOnDevice(machine);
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
  const steps = { title, url: started.url, email: added?.email, close, error, failed };
  if (started.device_code)
    return (
      <Steps {...steps}>
        <Shown code={started.device_code} />
      </Steps>
    );
  const busy = sendCode.isPending || login?.state === 'code_sent';
  const submit = () => {
    if (code.trim() && !busy && !failed) sendCode.mutate({ login_id: started.login_id, code: code.trim() });
  };
  return (
    <Steps {...steps} send={{ label: adding ? 'Add account' : 'Log in', busy, disabled: !code.trim(), onClick: submit }}>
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

function GithubSteps({ started, machine, close }: { started: Started; machine?: string; close: Close<true> }) {
  const title = `Add your GitHub account${useOnDevice(machine)}`;
  const cancel = useWrite('github.connect_cancel');
  const row = useGithub().data?.login;
  const login = row?.login_id === started.login_id ? row : undefined;
  useLoginEnd(login?.state, close, { cancel: () => cancel.mutate({ login_id: started.login_id }) });
  const failed = login?.state === 'failed';
  return (
    <Steps title={title} url={started.url} close={close} error={failed ? `Login failed: ${login.reason ?? ''}` : undefined} failed={failed}>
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

/** `send`: sends the pasted code; without it the code shown here is typed on the page, and there is only the login to wait for. A failed
 *  login leaves nothing to do but close. */
function Steps({
  title,
  url,
  email,
  close,
  error,
  failed,
  send,
  children,
}: {
  title: string;
  url: string;
  email?: string | null;
  close: Close<true>;
  error?: string;
  failed: boolean;
  send?: { label: string; disabled: boolean; busy: boolean; onClick: () => void };
  children: ReactNode;
}) {
  return (
    <ModalFrame
      title={title}
      size="sm"
      footer={
        failed ? (
          <Button onClick={() => close()}>Close</Button>
        ) : (
          <>
            {!send && (
              <span role="status" className="mr-auto flex items-center gap-2 text-sm text-muted">
                <Spinner />
                Waiting for login
              </span>
            )}
            <Button onClick={() => close()}>Cancel</Button>
            {send && (
              <Button variant="primary" icon={<Check />} disabled={send.disabled} busy={send.busy} onClick={send.onClick}>
                {send.label}
              </Button>
            )}
          </>
        )
      }
    >
      <ol className="flex flex-col gap-4">
        <Step n={1} label="Open the login page">
          <div className="flex flex-wrap items-center gap-x-3 text-sm">
            <a className="inline-flex items-center gap-1.5 text-accent" href={url} target="_blank" rel="noreferrer">
              <ExternalLink size={14} />
              {new URL(url).host}
            </a>
            {email && <span className="min-w-0 wrap-anywhere text-muted">{email}</span>}
          </div>
        </Step>
        <Step n={2} label={send ? 'Paste the code from the page' : 'Enter this code on the page'}>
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
