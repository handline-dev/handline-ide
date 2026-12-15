// In the message box's place while the person's own seat of the agent cannot start (agents.list seat_wait).
import type { AgentView } from '@handline/client';
import { useRead, useWrite } from '@handline/app-data';
import { Ban, KeyRound, PowerOff } from 'lucide-react';
import { Button } from '#src/ui/Button.tsx';
import { openAccountSteps } from '#src/usage/LoginSteps.tsx';

const VENDOR_NAME: Record<string, string> = { claude: 'Claude', codex: 'Codex' };

export type SeatWaitWord = NonNullable<AgentView['seat_wait']>;

export function SeatWait({ agent, wait }: { agent: AgentView; wait: SeatWaitWord }) {
  if (wait === 'no_account') return <AddSeatAccount agent={agent} />;
  const [Icon, label] = wait === 'machine_off' ? [PowerOff, 'Device off'] : [Ban, 'Your accounts not allowed here'];
  return (
    <div role="status" className="my-3 flex items-center justify-center gap-2 rounded-lg border border-border py-3 text-sm text-muted">
      <Icon size={16} />
      {label}
    </div>
  );
}

function AddSeatAccount({ agent }: { agent: AgentView }) {
  const seat = agent.seat_login;
  const vendor = seat?.vendor ?? 'claude';
  const title = `Add your ${VENDOR_NAME[vendor] ?? vendor} account`;
  const machine = useRead('workspaces.list', {}).data?.workspaces.find((w) => w.key === agent.workspace)?.machine;
  const add = useWrite('account.add', 'new');
  const login = useWrite('account.login');
  const start = async () => {
    try {
      // One added before, its login cancelled or failed, is logged in rather than another added.
      const account = seat?.account ?? (await add.mutateAsync({ vendor })).account;
      openAccountSteps(title, account, await login.mutateAsync({ account, ...(machine ? { machine } : {}) }));
    } catch {
      // The write has told the refusal.
    }
  };
  return (
    <div className="my-3 flex justify-center">
      <Button
        variant="primary"
        icon={<KeyRound />}
        busy={add.isPending || login.isPending}
        disabled={!machine || !seat}
        onClick={() => void start()}
      >
        {title}
      </Button>
    </div>
  );
}
