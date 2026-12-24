// The person's own GitHub: People's Your GitHub rows, one a device, and a device page's Connect GitHub.
import { useGithub, useRead, useWrite } from '@handline/app-data';
import { useMe } from '@handline/app-react';
import { Laptop, Trash2 } from 'lucide-react';
import { useMachines } from '#src/connection/PlaceWord.tsx';
import { GitHubMark } from '#src/settings/SignInButtons.tsx';
import { Button } from '#src/ui/Button.tsx';
import { confirmAt } from '#src/ui/confirmAt.tsx';
import { useGithubSteps } from '#src/usage/LoginSteps.tsx';

/** Starts the person's GitHub login and opens its page and code in the login window. One left waiting (its dialog went with a closed
 * window) is ended first, as the daemon takes one at a time. `machine` is the node to connect on, the master when left out. */
export function useConnectGithub({ machine }: { machine?: string } = {}) {
  const waiting = useGithub().data?.login;
  const connect = useWrite('github.connect');
  const cancel = useWrite('github.connect_cancel');
  const openSteps = useGithubSteps();
  const start = async () => {
    try {
      if (waiting?.state === 'waiting') await cancel.mutateAsync({ login_id: waiting.login_id });
      openSteps({ started: await connect.mutateAsync(machine ? { machine } : {}), machine });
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

/** One device of theirs on People: its GitHub login or a dash, Connect when none, Remove when one. */
function GithubLine({ machine, name, login }: { machine: string; name: string; login: string | null }) {
  const { start, busy } = useConnectGithub({ machine });
  const disconnect = useWrite('github.disconnect');
  const remove = (anchor: HTMLElement, gh: string) =>
    void confirmAt(anchor, {
      title: `Remove ${gh} on ${name}?`,
      confirmText: 'Remove',
      danger: true,
      icon: <Trash2 />,
      run: () => disconnect.mutateAsync({ login: gh, machine }),
    });
  return (
    <li className="flex items-center gap-3 border-b border-border py-2.5 text-sm">
      <span className="size-4 shrink-0 text-muted">
        <GitHubMark />
      </span>
      <span className={`w-48 shrink-0 truncate ${login ? 'text-fg' : 'text-muted'}`}>{login ?? '—'}</span>
      <span className="flex min-w-0 items-center gap-1.5 truncate text-muted">
        <Laptop size={14} className="shrink-0" />
        {name}
      </span>
      {login ? (
        <Button size="sm" variant="ghost" className="text-danger" icon={<Trash2 />} onClick={(e) => remove(e.currentTarget, login)}>
          Remove
        </Button>
      ) : (
        <Button size="sm" icon={<GitHubMark />} busy={busy} onClick={() => void start()}>
          Connect
        </Button>
      )}
      <span className="flex-1" />
    </li>
  );
}

/** People > Your GitHub: a row for each device of theirs, with the GitHub it is logged in to there. */
export function YourGithub() {
  const me = useMe();
  const nodes = (useRead('node.status', {}).data?.nodes ?? []).filter((n) => n.person === me);
  const machines = useMachines();
  const links = (useGithub().data?.connections ?? []).filter((c) => c.person === me);
  if (!nodes.length) return null;
  return (
    <section className="flex flex-col gap-2 pt-8">
      <h2 className="text-base font-semibold text-fg">Your GitHub</h2>
      <ul className="border-t border-border">
        {nodes.map((n) => (
          <GithubLine
            key={n.id}
            machine={n.id}
            name={machines.self(n.id) ? `${n.name} · this Mac` : n.name}
            login={links.find((c) => c.machine === n.id)?.login ?? null}
          />
        ))}
      </ul>
    </section>
  );
}
