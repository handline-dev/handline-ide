// A joined cluster's own page, where Join lands: who is in it, then the person's next steps there: their Claude account, their GitHub
// (optional), and the first chat with the workspace's lead once an account can run it.
import { useAccounts, useGithub, useNameOf, useRead, useWrite } from '@handline/app-data';
import { useMe } from '@handline/app-react';
import { Check, KeyRound, MessageSquare } from 'lucide-react';
import type { ReactNode } from 'react';
import { spaceOf, useCluster, useClusterName, useJoined } from '#src/connection/clusters.tsx';
import { goAgent } from '#src/layout/openTab.tsx';
import { usePersisted } from '#src/persist/kv.ts';
import { PersonFace } from '#src/settings/PersonFace.tsx';
import { GitHubMark } from '#src/settings/SignInButtons.tsx';
import { usePeople } from '#src/settings/data/people.ts';
import { openSettings } from '#src/settings/open.ts';
import { Button } from '#src/ui/Button.tsx';
import { useConnectGithub } from '#src/usage/GithubAccount.tsx';

export function ClusterWelcome() {
  const cluster = useCluster();
  // The name the shell joined it by, as the Joined toast says it; the cluster's own word until the list has it.
  const said = useClusterName()?.name ?? '';
  const name = useJoined().find((j) => j.id === cluster)?.name || said;
  const { rows } = usePeople();
  const claude = useMyClaude(cluster);
  const github = useConnectGithub();
  const me = useMe();
  const hasGithub = (useGithub().data?.connections ?? []).some((c) => c.person === me && c.state !== 'disconnecting');
  const ws = useRead('workspaces.list', {}).data?.workspaces.find((w) => w.lead);
  const lead = ws?.lead ?? null;
  // Named as the sidebar names it, inside its workspace: bare.
  const nameOf = useNameOf(ws?.key);
  return (
    <div className="m-auto flex w-full max-w-lg flex-col gap-4 p-6">
      <div className="flex flex-col gap-1.5">
        <h1 className="font-semibold text-fg">{name}</h1>
        <span className="flex items-center gap-2 text-sm text-muted">
          <span className="flex -space-x-1.5">
            {rows.map((p) => (
              <PersonFace key={p.key} name={p.display_name} />
            ))}
          </span>
          <span className="truncate">{rows.map((p) => (p.you ? 'You' : p.display_name)).join(' · ')}</span>
        </span>
      </div>
      <ol className="flex flex-col border-t border-border">
        <StepRow n={1} done={!!claude.done} label="Add your Claude account">
          {claude.done ? (
            <span className="truncate text-xs text-muted">claude{claude.done.email ? ` · ${claude.done.email}` : ''}</span>
          ) : (
            <Button variant="primary" icon={<KeyRound />} busy={claude.busy} onClick={claude.add}>
              Add Claude account
            </Button>
          )}
        </StepRow>
        <StepRow n={2} done={hasGithub} label="Connect GitHub" note="optional">
          {!hasGithub && (
            <Button icon={<GitHubMark />} busy={github.busy} onClick={() => void github.start()}>
              Connect
            </Button>
          )}
        </StepRow>
        {lead && (
          <StepRow n={3} done={false} label={`Say hi to ${nameOf(lead)}`} off={!claude.done}>
            <Button
              variant={claude.done ? 'primary' : 'secondary'}
              icon={<MessageSquare />}
              disabled={!claude.done}
              onClick={() => goAgent(spaceOf(cluster, lead))}
            >
              Open chat
            </Button>
          </StepRow>
        )}
      </ol>
    </div>
  );
}

function StepRow({
  n,
  done,
  label,
  note,
  off,
  children,
}: {
  n: number;
  done: boolean;
  label: string;
  note?: string;
  off?: boolean;
  children: ReactNode;
}) {
  return (
    <li className="flex h-14 items-center gap-3 border-b border-border text-sm">
      {done ? (
        <span className="grid size-5 shrink-0 place-items-center rounded-full bg-success text-bg">
          <Check size={12} strokeWidth={3} />
        </span>
      ) : (
        <span className="grid size-5 shrink-0 place-items-center rounded-full border border-border text-xs text-muted">{n}</span>
      )}
      <span className={`min-w-0 flex-1 truncate ${done || off ? 'text-muted' : 'text-fg'}`}>
        {label}
        {note && <span className="text-muted"> · {note}</span>}
      </span>
      {children}
    </li>
  );
}

/** The Claude account the person added from this page, kept per cluster; done once it is logged in. */
function useMyClaude(cluster: string) {
  const [mine, setMine] = usePersisted<string | null>(`welcome-claude:${cluster}`, null);
  const accounts = useAccounts().data?.accounts ?? [];
  const write = useWrite('account.add', 'new');
  const done = accounts.find((a) => a.name === mine && a.vendor === 'claude' && a.login_state === 'ok') ?? null;
  const add = () => {
    const names = accounts.map((a) => a.name);
    let i = names.length + 1;
    while (names.includes(`account-${i}`)) i++;
    const account = `account-${i}`;
    write.mutate(
      { account, vendor: 'claude' },
      {
        onSuccess: () => {
          setMine(account);
          openSettings({ section: 'accounts', cluster, account });
        },
      },
    );
  };
  return { done, add, busy: write.isPending };
}
