// In the bar that asks to connect the agent's tool: "or <other tool>", which connects that one and then offers the move to it.
import { useAccounts, type LoginNeed } from '@handline/app-data';
import { useEffect, useRef } from 'react';
import { openMoveSwitch } from '#src/chat/agent/MoveSwitch.tsx';
import { AI_VENDORS } from '#src/onboarding/data/steps.ts';
import { vendorOf } from '#src/onboarding/vendors.tsx';
import { useLoginWindow } from '#src/usage/LoginSteps.tsx';

export function ConnectOther({ agent, need }: { agent: string; need: LoginNeed }) {
  const login = useLoginWindow();
  const accounts = useAccounts().data?.accounts;
  const latest = useRef(accounts);
  useEffect(() => void (latest.current = accounts));
  const other = AI_VENDORS.find((v) => v !== need.vendor);
  if (!other) return null;
  const connect = () =>
    void login.open({ vendor: other, machine: need.machine }).then((done) => {
      if (!done) return;
      // Connected the other tool: offer the move to it.
      const to = latest.current?.find((a) => a.vendor === other && a.login_state === 'ok');
      if (to) openMoveSwitch(agent, to);
    });
  return (
    <span className="shrink-0 text-muted">
      or{' '}
      <button type="button" disabled={login.busy} onClick={connect} className="text-accent hover:underline">
        {vendorOf(other).name}
      </button>
    </span>
  );
}
