// Over the message box while the agent's tool has no account of the person's yet: one line naming the tool it runs on, the other tool,
// and Connect. Connect opens the one login window (LoginSteps.tsx); the other tool connects it, then offers the move to it.
import { useAccounts, type LoginNeed } from '@handline/app-data';
import { Download, KeyRound } from 'lucide-react';
import { useEffect, useRef } from 'react';
import { openMoveSwitch } from '#src/chat/agent/MoveSwitch.tsx';
import { InstallButton, Installing } from '#src/install/install.tsx';
import { AI_VENDORS } from '#src/onboarding/data/steps.ts';
import { Mark, vendorOf } from '#src/onboarding/vendors.tsx';
import { Button } from '#src/ui/Button.tsx';
import { useLoginWindow } from '#src/usage/LoginSteps.tsx';

export function ConnectStrip({ agent, name, need }: { agent: string; name: string; need: LoginNeed }) {
  const login = useLoginWindow();
  const accounts = useAccounts().data?.accounts;
  const latest = useRef(accounts);
  useEffect(() => void (latest.current = accounts));
  const other = AI_VENDORS.find((v) => v !== need.vendor);
  const connect = (vendor: string) =>
    void login.open({ vendor, machine: need.machine }).then((done) => {
      if (!done || vendor === need.vendor) return;
      // Connected the other tool: offer the move to it.
      const to = latest.current?.find((a) => a.vendor === vendor && a.login_state === 'ok');
      if (to) openMoveSwitch(agent, to);
    });
  if (need.tool_missing) return <InstallStrip name={name} vendor={need.vendor} />;
  return (
    <div className="mb-2 flex min-w-0 items-center gap-3 rounded-lg border border-border px-3 py-2 text-sm">
      <Mark vendor={need.vendor} />
      <span className="min-w-0 flex-1 truncate">
        {name} runs on {vendorOf(need.vendor).name}
      </span>
      {other && (
        <span className="shrink-0 text-muted">
          or{' '}
          <button type="button" disabled={login.busy} onClick={() => connect(other)} className="text-accent hover:underline">
            {vendorOf(other).name}
          </button>
        </span>
      )}
      <Button variant="primary" icon={<KeyRound />} busy={login.busy} onClick={() => connect(need.vendor)}>
        Connect
      </Button>
    </div>
  );
}

/** The agent's tool is not on its machine, so there is nothing to log in to: Install puts it in, and Connect follows once it is there. */
function InstallStrip({ name, vendor }: { name: string; vendor: string }) {
  const tool = vendorOf(vendor).name;
  return (
    <div className="mb-2 flex min-w-0 flex-col gap-2 rounded-lg border border-border px-3 py-2 text-sm">
      <div className="flex min-w-0 items-center gap-3">
        <Mark vendor={vendor} />
        <span className="min-w-0 flex-1 truncate">
          {name} needs {tool}
        </span>
        <InstallButton tool={vendor} variant="primary" icon={<Download />}>
          Install
        </InstallButton>
      </div>
      <Installing tool={vendor} />
    </div>
  );
}
