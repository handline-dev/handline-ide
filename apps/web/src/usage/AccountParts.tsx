import { ArrowLeftRight, Check } from 'lucide-react';
// The modals of an opened account row: Rename and Remove.
import { useKept } from '@handline/app-react';
import type { Account } from '@handline/client';
import { olderCall, useAccounts, useWrite } from '@handline/app-data';
import { useHello } from '@handline/app-react';
import { useEffect } from 'react';
import { Button } from '#src/ui/Button.tsx';
import { Input } from '#src/ui/Field.tsx';
import { ModalFrame, openModal, type Close } from '#src/ui/modal.tsx';
import { useSetOne } from '#src/settings/data/setOne.ts';
import { toastFailed } from '#src/ui/toastFailed.ts';
import { AgentStack, useAccountAgents } from '#src/usage/AgentStack.tsx';

/** Remove, in a modal: while agents sit on the account it offers to move them off; once none do, the name typed confirms. */
export function removeAccount(a: Account) {
  return openModal<boolean>((close) => <RemoveModal account={a} close={close} />);
}

function RemoveModal({ account: given, close }: { account: Account; close: Close<boolean> }) {
  const a = useAccounts().data?.accounts.find((x) => x.name === given.name) ?? given;
  const { ordered } = useAccountAgents(a);
  const count = (
    <b className="text-fg">
      {ordered.length} {ordered.length === 1 ? 'agent' : 'agents'}
    </b>
  );
  if (ordered.length === 0) return <ConfirmRemove account={a} close={close} />;
  return (
    <ModalFrame
      title={`Remove ${a.label}?`}
      description={a.paused ? <>{count} move off after their turn</> : <>{count} are still on it</>}
      size="sm"
      footer={
        <>
          <Button onClick={() => close(false)}>Cancel</Button>
          {a.paused ? (
            <Button variant="danger" disabled>
              Remove
            </Button>
          ) : (
            <MoveOff account={a} />
          )}
        </>
      }
    >
      {/* Room above for the session badges and around for the working ring, so the body has nothing to scroll and no fade. */}
      <div className="pt-2 pb-1 pl-0.5">
        <AgentStack ordered={ordered} />
      </div>
    </ModalFrame>
  );
}

const PAUSED = true;

/** Stops new agents on the account, the row's own write, so the ones on it move off at their next turn. */
function MoveOff({ account: a }: { account: Account }) {
  const save = useSetOne(a.name);
  const hello = useHello();
  const move = () =>
    void save.setAsync('paused', PAUSED, { account: a.name }).catch((e: unknown) => {
      if (!olderCall(e, hello)) toastFailed("Couldn't stop", e);
    });
  return (
    <Button variant="primary" icon={<ArrowLeftRight />} busy={save.isPending} onClick={move}>
      Move agents off
    </Button>
  );
}

/** No agents on it: a dry run says whether it can go, and the name typed confirms. */
function ConfirmRemove({ account: a, close }: { account: Account; close: Close<boolean> }) {
  const plan = useWrite('account.remove', a.name);
  const remove = useWrite('account.remove', a.name);
  const [typed, setTyped] = useKept('account:remove-typed', '');
  const { mutate: dryRun } = plan;
  useEffect(() => dryRun({ account: a.name, dry_run: true }), [dryRun, a.name]);
  const would = plan.data?.would_remove === true;
  return (
    <ModalFrame
      title={`Remove ${a.label}?`}
      description={
        <>
          Type <b className="text-fg">{a.label}</b> to confirm
        </>
      }
      size="sm"
      footer={
        <>
          <Button onClick={() => close(false)}>Cancel</Button>
          <Button
            variant="danger"
            disabled={!would || typed.trim() !== a.label}
            busy={remove.isPending}
            onClick={() => remove.mutate({ account: a.name, confirm: a.name }, { onSuccess: () => close(true) })}
          >
            Remove
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-2">
        <Input
          autoFocus
          autoComplete="off"
          aria-label="Type the account name to confirm"
          value={typed}
          onChange={(e) => setTyped(e.target.value)}
        />
        {plan.isPending && <p className="text-muted">Checking what removing it would do…</p>}
      </div>
    </ModalFrame>
  );
}

/** Rename, in a modal: the name screens show (the account's alias); empty goes back to its own name. */
export function renameAccount(a: Account) {
  return openModal<void>((close) => <RenameModal account={a} close={close} />);
}

function RenameModal({ account: a, close }: { account: Account; close: Close<void> }) {
  const save = useSetOne(a.name);
  const [label, setLabel] = useKept('account:label', a.label);
  const same = label.trim() === a.label;
  const submit = () => {
    if (same || save.isPending) return;
    save.setAsync('label', label.trim(), { account: a.name }).then(
      () => close(),
      () => {},
    );
  };
  return (
    <ModalFrame
      title="Rename account"
      size="sm"
      footer={
        <>
          <Button onClick={() => close()}>Cancel</Button>
          <Button variant="primary" icon={<Check />} disabled={same} busy={save.isPending} onClick={submit}>
            Save
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-2">
        <Input
          autoFocus
          autoComplete="off"
          aria-label="Account name"
          maxLength={40}
          placeholder={a.label}
          value={label}
          onChange={(e) => setLabel(e.target.value)}
          onKeyDown={(e) => e.key === 'Enter' && submit()}
        />
      </div>
    </ModalFrame>
  );
}
