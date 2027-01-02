/* eslint-disable handline/copy -- the owner-approved Settings design's words */
// The person's own GitHub: Account's Where agents push code rows, one a device, and a device page's Connect GitHub.
import { useGithub, useRead, useWrite } from '@handline/app-data';
import { useMe } from '@handline/app-react';
import type { Methods } from '@handline/client';
import { Download, Ellipsis, GitBranch, Laptop, LogOut, RotateCw, Trash2, TriangleAlert } from 'lucide-react';
import { useRef } from 'react';
import { IconButton } from '#src/ui/IconButton.tsx';
import { Menu, MenuItem } from '#src/ui/Menu.tsx';
import { useAlone } from '#src/settings/data/devices.ts';
import { useMachines } from '#src/connection/PlaceWord.tsx';
import { Section } from '#src/settings/RegistryRow.tsx';
import { GitHubMark } from '#src/settings/SignInButtons.tsx';
import { Button } from '#src/ui/Button.tsx';
import { DidntLine } from '#src/ui/DidntLine.tsx';
import { confirmAt } from '#src/ui/confirmAt.tsx';
import { InstallButton, Installing, useMissing } from '#src/install/install.tsx';
import { pressedScope } from '#src/ui/modal.tsx';
import { useGithubSteps } from '#src/usage/LoginSteps.tsx';

/** Starts the person's GitHub login and opens its page and code in the login window. One left waiting (its dialog went with a closed
 * window) is ended first, as the daemon takes one at a time. `machine` is the node to connect on, the master when left out. */
export function useConnectGithub({ machine }: { machine?: string } = {}) {
  const github = useGithub().data;
  const waiting = github?.login;
  const connect = useWrite('github.connect');
  const cancel = useWrite('action.cancel');
  const openSteps = useGithubSteps();
  const start = async (options: { machine?: string } = {}) => {
    const target = options.machine ?? machine;
    // The cluster the press was in: the window opens after the replies, when the last-pressed scope may be another.
    const scope = pressedScope();
    try {
      const action = github?.last_action;
      if (waiting?.state === 'waiting' && action?.state === 'running') await cancel.mutateAsync({ id: action.id });
      openSteps({ started: await connect.mutateAsync(target ? { machine: target } : {}), machine: target, scope });
    } catch {
      // The write has told the refusal.
    }
  };
  return { start, busy: connect.isPending || cancel.isPending };
}

/** Connects the person's GitHub on one device, from that device's page. */
export function ConnectGithubButton({ machine }: { machine: string }) {
  const { start, busy } = useConnectGithub({ machine });
  const needsGh = useNeedsGh(machine);
  return needsGh ? (
    <InstallGh />
  ) : (
    <Button icon={<GitHubMark />} busy={busy} onClick={() => void start()}>
      Connect GitHub
    </Button>
  );
}

/** Whether `machine` is this Mac and lacks gh: only the daemon's own Mac can install it (tools.install). */
function useNeedsGh(machine: string) {
  const machines = useMachines();
  return useMissing('gh') !== null && machines.self(machine);
}

/** Install gh, gone while it installs; its line is Installing. */
function InstallGh() {
  return (
    <InstallButton tool="gh" size="sm" icon={<Download />}>
      Install gh
    </InstallButton>
  );
}

type Connection = Methods['github.list']['result']['connections'][number];

/** One device of theirs on People: its GitHub login or a dash, Connect when none, Remove when one; a sign-in GitHub no longer takes says
 * so, with Sign in and Sign out in its menu. */
function GithubLine({ machine, name, link, alone }: { machine: string; name: string; link: Connection | undefined; alone: boolean }) {
  const login = link?.login || null;
  const leaving = link?.state === 'disconnecting';
  const ended = !leaving && link?.reason === 'ended';
  const more = useRef<HTMLSpanElement>(null);
  const { start, busy } = useConnectGithub({ machine });
  const state = login ? 'Signed in' : 'Not signed in';
  const aloneNote = login ? null : "Agents can't push yet";
  const disconnect = useWrite('github.disconnect');
  const needsGh = useNeedsGh(machine);
  const remove = (anchor: HTMLElement, gh: string) =>
    void confirmAt(anchor, {
      title: `Remove ${gh} on ${name}?`,
      confirmText: 'Remove',
      danger: true,
      icon: <Trash2 />,
      run: () => disconnect.mutateAsync({ login: gh, machine }),
    });
  const signIn = needsGh ? (
    <InstallGh />
  ) : (
    <Button size="sm" icon={<GitHubMark />} busy={busy} onClick={() => void start()}>
      Sign in
    </Button>
  );
  const detail = leaving ? (
    <span className="truncate text-xs text-muted">Signs out when it is back online</span>
  ) : ended ? (
    <>
      <span className="flex min-w-0 items-start gap-1 text-xs text-muted">
        <TriangleAlert size={12} className="mt-0.5 shrink-0 text-warning-text" />
        <span>
          <span className="text-warning-text">Sign-in ended</span> · agents there can't push
        </span>
      </span>
      {needsGh && <Installing tool="gh" />}
    </>
  ) : !login && needsGh ? (
    <Installing tool="gh" fallback="Not signed in · needs gh, GitHub's command-line tool" />
  ) : (
    <span className="truncate text-xs text-muted">
      {alone ? aloneNote : state === 'Signed in' ? state : `${state} · agents there can't push`}
    </span>
  );
  return (
    <li className={`flex items-center gap-2 py-2.5 pr-4 text-sm pl-4`}>
      {!alone && (
        <span className="grid size-4 shrink-0 place-items-center">
          <Laptop size={14} className="text-muted" />
        </span>
      )}
      <span className="flex min-w-0 flex-1 flex-col">
        {!(alone && (ended || leaving)) && <span className="truncate text-fg">{alone ? state : name}</span>}
        {detail}
      </span>
      {leaving ? null : ended && login ? (
        <>
          {signIn}
          <span ref={more} className="flex">
            <Menu
              align="end"
              trigger={
                <IconButton label={`More for ${name}`}>
                  <Ellipsis size={14} />
                </IconButton>
              }
            >
              <MenuItem icon={<LogOut size={14} />} onClick={() => remove(more.current!.querySelector('button')!, login)}>
                Sign out
              </MenuItem>
            </Menu>
          </span>
        </>
      ) : login ? (
        <Button size="sm" variant="ghost" icon={<LogOut />} onClick={(e) => remove(e.currentTarget, login)}>
          Sign out
        </Button>
      ) : (
        signIn
      )}
    </li>
  );
}

/** Beside GitHub's failed line: connects again on the main computer, as the last try did unless a device's own Sign in was used. */
function TryAgain() {
  const { start, busy } = useConnectGithub();
  return (
    <Button size="sm" icon={<RotateCw />} busy={busy} onClick={() => void start()}>
      Try again
    </Button>
  );
}

/** Account > Where agents push code: a row for each device of theirs, with the GitHub it is logged in to there. */
export function YourGithub() {
  const me = useMe();
  const nodes = (useRead('node.status', {}).data?.nodes ?? []).filter((n) => n.person === me);
  const machines = useMachines();
  const github = useGithub().data;
  const alone = useAlone();
  const links = (github?.connections ?? []).filter((c) => c.person === me);
  const failed = github?.last_action?.state === 'failed' ? github.last_action : undefined;
  if (!nodes.length) return null;
  const login = links[0]?.login;
  return (
    <Section
      title="Where agents push code"
      icon={<GitBranch size={16} />}
      about={
        alone
          ? 'Agents push branches and open pull requests with this sign-in.'
          : 'Agents push branches and open pull requests with this sign-in. Each device signs in on its own.'
      }
    >
      <div className="flex items-center gap-3 px-4 py-3">
        <div className="flex min-w-0 flex-1 flex-col">
          <div className="flex items-center gap-2 text-sm font-medium text-fg">
            <span className="size-4 shrink-0">
              <GitHubMark />
            </span>
            GitHub
            {login && <span className="font-normal text-muted">{login}</span>}
          </div>
          {failed && <DidntLine what="Didn't connect" said={failed.said} />}
        </div>
        {failed && <TryAgain />}
      </div>
      <ul className="divide-y divide-border border-t border-border">
        {nodes.map((n) => (
          <GithubLine
            key={n.id}
            machine={n.id}
            name={machines.self(n.id) ? `${n.name} · this Mac` : n.name}
            alone={alone}
            link={links.find((c) => c.machine === n.id)}
          />
        ))}
      </ul>
    </Section>
  );
}
