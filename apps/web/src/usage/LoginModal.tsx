// A login's window, shown over the page: the vendor's own login runs in it and the person types into it.
import { loginRunning } from '@handline/app-core/usage';
import { useAccounts, useWrite } from '@handline/app-data';
import { X } from 'lucide-react';
import { useEffect } from 'react';
import { PaneTab } from '#src/tools/TerminalTab.tsx';
import { Button } from '#src/ui/Button.tsx';
import { ModalFrame, openModal, type Close } from '#src/ui/modal.tsx';

const shown = new Set<string>();

export function showLogin(name: string, loginId: string, terminal: string): void {
  if (shown.has(loginId)) return;
  shown.add(loginId);
  void openModal((close) => <LoginModal name={name} loginId={loginId} terminal={terminal} close={close} />).finally(() =>
    shown.delete(loginId),
  );
}

/** The vendor's login window; Cancel ends the login. It closes on its own once the login ends. */
function LoginModal({ name, loginId, terminal, close }: { name: string; loginId: string; terminal: string; close: Close<void> }) {
  const cancel = useWrite('account.login_cancel', name);
  const list = useAccounts().data?.accounts;
  const a = list?.find((x) => x.name === name);
  const ended = !!list && (!a || a.login?.login_id !== loginId || !loginRunning(a));
  useEffect(() => {
    if (ended) close();
  }, [ended, close]);
  return (
    <ModalFrame
      title={`Log in to ${a?.label ?? name}`}
      size="xl"
      footer={
        <Button
          busy={cancel.isPending}
          icon={<X size={13} />}
          onClick={() => cancel.mutate({ login_id: loginId }, { onSettled: () => close() })}
        >
          Cancel login
        </Button>
      }
    >
      <div className="flex h-96 min-h-0 overflow-hidden rounded-md">
        <PaneTab handle={terminal} label="Login" />
      </div>
    </ModalFrame>
  );
}
