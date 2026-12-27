// Connect an AI tool without leaving where it was asked: pick the tool, then its login, in one modal whose page slides.
import { useAgentOptions, useAccounts, useLoginStart, useWrite, type LoginNeed, type LoginStarted } from '@handline/app-data';
import { Check } from 'lucide-react';
import { useState } from 'react';
import { AI_VENDORS } from '#src/onboarding/data/steps.ts';
import { vendorOf } from '#src/onboarding/vendors.tsx';
import { openModal, pressedScope, type Close } from '#src/ui/modal.tsx';
import { StepModal } from '#src/ui/StepModal.tsx';
import { ToolLogo } from '#src/ui/ToolLogo.tsx';
import { AccountSteps, useOnDevice } from '#src/usage/LoginSteps.tsx';

/** What the modal needs of a login need: the tool and device it asked for, and the accounts that tool has there. */
type Aim = Pick<LoginNeed, 'vendor' | 'accounts'> & Partial<Pick<LoginNeed, 'machine'>>;

/** Opens the connect modal for what `need` asks; `agent`: the one waiting, moved to the other tool when that is the one connected. */
export function openConnectTool(need: Aim, agent?: string) {
  return openModal<true>((close) => <ConnectTool need={need} agent={agent} close={close} />, { scope: pressedScope() });
}

function ConnectTool({ need, agent, close }: { need: Aim; agent?: string; close: Close<true> }) {
  const [vendor, setVendor] = useState(need.vendor);
  const [login, setLogin] = useState<LoginStarted | null>(null);
  const [step, setStep] = useState(0);
  const { start, busy } = useLoginStart();
  const all = useAccounts().data?.accounts;
  const move = useWrite('agent.move', agent);
  const options = useAgentOptions(agent).data;
  const onDevice = useOnDevice(need.machine);
  const name = vendorOf(vendor).name;
  const next = async () => {
    try {
      // The tool the agent waits on logs in its own account again; another tool gets a new one.
      setLogin(
        await start({
          account: vendor === need.vendor ? need.accounts.find((n) => all?.some((a) => a.name === n)) : undefined,
          vendor,
          machine: need.machine,
        }),
      );
      setStep(1);
    } catch {
      // The write has told the refusal.
    }
  };
  const done = (account: string) => {
    if (!agent || vendor === need.vendor) return;
    const model = options?.move_models?.find((m) => m.tool === vendor)?.model;
    move.mutate({ agent, account, model });
  };
  return (
    <StepModal
      title="Connect an AI tool"
      size="md"
      onClose={() => close()}
      step={step}
      steps={[
        {
          body: (
            <div role="radiogroup" aria-label="AI tool" className="flex flex-col gap-2">
              {AI_VENDORS.map((v) => (
                <Row key={v} vendor={v} on={v === vendor} onPick={() => setVendor(v)} />
              ))}
            </div>
          ),
          next: { label: 'Continue', onClick: () => void next(), busy },
        },
        {
          title: `Connect ${name}${onDevice}`,
          own: true,
          body: login && (
            <AccountSteps
              key={login.started.login_id}
              account={login.account}
              vendor={vendor}
              started={login.started}
              machine={need.machine}
              back={() => setStep(0)}
              close={close}
              onDone={() => done(login.account)}
            />
          ),
        },
      ]}
    />
  );
}

function Row({ vendor, on, onPick }: { vendor: string; on: boolean; onPick: () => void }) {
  return (
    <button
      type="button"
      role="radio"
      aria-checked={on}
      onClick={onPick}
      className={`flex h-11 w-full items-center gap-3 rounded-md border px-3 text-left text-sm outline-none focus-visible:ring-2 focus-visible:ring-accent ${
        on ? 'border-accent' : 'border-border hover:border-muted'
      }`}
    >
      <ToolLogo tool={vendor} size={16} brand />
      <span className="min-w-0 flex-1 truncate">{vendorOf(vendor).name}</span>
      {on && <Check size={16} className="shrink-0 text-accent" aria-hidden />}
    </button>
  );
}
