// The person's own GitHub in Settings > Accounts: Add account's GitHub choice, and its row once connected.
import { useGithub, useWrite } from '@handline/app-data';
import { useMe } from '@handline/app-react';
import { Trash2 } from 'lucide-react';
import { MachinesOf, useMachines } from '#src/connection/PlaceWord.tsx';
import { GitHubMark } from '#src/settings/SignInButtons.tsx';
import { Button } from '#src/ui/Button.tsx';
import { confirmAt } from '#src/ui/confirmAt.tsx';
import { openGithubSteps } from '#src/usage/LoginSteps.tsx';

/** Starts the person's GitHub login and opens its page and code in the steps dialog. One left waiting (its dialog went with a closed
 * window) is ended first, as the daemon takes one at a time. `machine` is the node to connect on, the master when left out. */
export function useConnectGithub({ machine }: { machine?: string } = {}) {
  const waiting = useGithub().data?.login;
  const connect = useWrite('github.connect');
  const cancel = useWrite('github.connect_cancel');
  const start = async () => {
    try {
      if (waiting?.state === 'waiting') await cancel.mutateAsync({ login_id: waiting.login_id });
      openGithubSteps('Add your GitHub account', await connect.mutateAsync(machine ? { machine } : {}));
    } catch {
      // The write has told the refusal.
    }
  };
  return { start, busy: connect.isPending || cancel.isPending };
}

/** Connects the person's GitHub on one device, from that device's page. */
export function ConnectGithubButton({ machine }: { machine: string }) {
  const { start, busy } = useConnectGithub({ machine });
  return (
    <Button icon={<GitHubMark />} busy={busy} onClick={() => void start()}>
      Connect GitHub
    </Button>
  );
}

/** A row for each GitHub connection of theirs, one a device. */
export function GithubRows() {
  const me = useMe();
  const machines = useMachines();
  const disconnect = useWrite('github.disconnect');
  const mine = (useGithub().data?.connections ?? []).filter((c) => c.person === me);
  const remove = (anchor: HTMLElement, { login, machine }: { login: string; machine: string }) =>
    void confirmAt(anchor, {
      title: `Remove ${login} on ${machines.name(machine)}?`,
      confirmText: 'Remove',
      danger: true,
      icon: <Trash2 />,
      run: () => disconnect.mutateAsync({ login, machine }),
    });
  return mine.map((c) => (
    <section key={`${c.machine} ${c.login}`} className="flex items-center gap-3 border-b border-border p-4 pl-11">
      <span className="size-4 shrink-0 text-muted">
        <GitHubMark />
      </span>
      <div className="flex min-w-0 flex-1 flex-col">
        <span className="flex gap-3">
          <span className="truncate text-sm text-fg">{c.login}</span>
          {c.name && <span className="truncate text-sm text-muted">{c.name}</span>}
        </span>
        <MachinesOf ids={[c.machine]} lead="Logged in on" />
      </div>
      <Button variant="ghost" className="text-danger" onClick={(e) => remove(e.currentTarget, c)}>
        <Trash2 size={13} />
        Remove
      </Button>
    </section>
  ));
}
