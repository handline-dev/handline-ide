// The AI logins a device misses for the agents that have to run there, as the daemon names them (LoginNeed): what a card, a Requests row
// or a move shows of one, and the start of its login.
import type { Account, AgentView, Methods, Node } from '@handline/client';
import { loginRunning } from '@handline/app-core/usage';
import { useMe } from '@handline/app-react';
import { useAccounts, useAgents, useRead, useTask } from '#src/read.ts';
import { useWrite } from '#src/write.ts';

/** How many agents a missing login holds: "3 agents wait". */
export const agentsWait = (n: number): string => `${n} ${n === 1 ? 'agent waits' : 'agents wait'}`;

export type LoginNeed = NonNullable<AgentView['needs_login']>;
/** An account and where it is to be logged in, the daemon's own machine when `machine` is left out. `account` left out: a new one of that tool is added first. */
export type LoginAim = { account?: string; vendor: string; machine?: string };
export type LoginStarted = { account: string; started: Methods['account.login']['result'] };

const TOOL: Record<string, string> = { claude: 'Claude', codex: 'Codex' };
export const toolName = (vendor: string): string => TOOL[vendor] ?? vendor;
/** The program to install: Claude's is Claude Code, so it is not read as the desktop app. */
const CLI: Record<string, string> = { claude: 'Claude Code', codex: 'Codex' };

/** Whether the account is logged in on that device. The daemon's own login may still be unread, which is no missing one. */
export const loggedInOn = (a: Account, node: Pick<Node, 'id' | 'self'>): boolean =>
  node.self ? a.login_state !== 'needs_login' : a.machines.includes(node.id);

/** Whether the account's newest login was for that device: one with no machine ran on the daemon's own. */
const newestOn = (a: Account, node: Pick<Node, 'id' | 'self'>): boolean => (a.login?.machine ? a.login.machine === node.id : node.self);
/** Whether a login of the account runs on that device now, whoever started it. */
export const loggingInOn = (a: Account, node: Pick<Node, 'id' | 'self'>): boolean => loginRunning(a) && newestOn(a, node);

/** The device of the task the agent works on: null with no task or one that has no device yet, undefined until it is read. */
export function useTaskDevice(agent: string): string | null | undefined {
  const id = useAgents().data?.agents.find((a) => a.key === agent)?.task?.id;
  // With one device there is nothing to tell apart, so no task is read for it.
  const several = (useRead('node.status', {}).data?.nodes.length ?? 0) > 1;
  const task = useTask(id ?? 0, { enabled: several && id !== undefined });
  return taskDeviceOf(several ? id : undefined, task);
}

/** What was read of task `id` says of its device; a failed reread keeps what the last read said. */
export function taskDeviceOf(
  id: number | undefined,
  task: { data?: { device?: string | null }; isError: boolean },
): string | null | undefined {
  if (id === undefined) return null;
  if (task.data) return task.data.device ?? null;
  return task.isError ? null : undefined;
}

/** The device the agent's work is on: its task's, else its workspace's; undefined until it is read. */
export function useAgentDevice(agent: string): Node | undefined {
  const row = useAgents().data?.agents.find((a) => a.key === agent);
  const workspaces = useRead('workspaces.list', {}).data?.workspaces;
  const nodes = useRead('node.status', {}).data?.nodes;
  const task = useTaskDevice(agent);
  if (!row || !workspaces || task === undefined) return undefined;
  const machine = task ?? workspaces.find((w) => w.key === row.workspace)?.machine;
  return nodes?.find((n) => (machine ? n.id === machine : n.self));
}

/** The accounts the agent can run on where it is: the ones logged in on its device, and `current`, the one it is on. */
export function useAccountsThere(agent: string, current?: string | null): Account[] {
  const device = useAgentDevice(agent);
  const accounts = useAccounts().data?.accounts ?? [];
  return accounts.filter((a) => a.name === current || (!!device && loggedInOn(a, device)));
}

/** What a need says of itself on the device `name`: a missing tool is to be installed first, else an account or its login is missing. */
export function loginNeedText(need: LoginNeed, name: string): { missing: string; needs: string } {
  const tool = toolName(need.vendor);
  if (need.tool_missing) {
    const cli = CLI[need.vendor] ?? tool;
    return { missing: `Install ${cli} on ${name}`, needs: `Install ${cli}` };
  }
  const what = `${tool} ${need.accounts.length ? 'login' : 'account'}`;
  return { missing: `${name} needs a ${what}`, needs: `Needs a ${what}` };
}

/** What a missing login shows: its title, the accounts that would do, best first, the one logging in on the device now (started on any of
 * the person's devices), and why the last login of one of them there failed. */
export function useLoginNeed(need: LoginNeed) {
  const all = useAccounts().data?.accounts ?? [];
  const device = useRead('node.status', {}).data?.nodes.find((n) => n.id === need.machine);
  const accounts = need.accounts.flatMap((name) => all.find((a) => a.name === name) ?? []);
  const name = device?.name ?? 'Device';
  const there = device ? accounts.filter((a) => newestOn(a, device)) : [];
  const running = there.find(loginRunning);
  const failed = there.find((a) => a.login?.state === 'failed')?.login;
  const { missing, needs } = loginNeedText(need, name);
  return {
    device: name,
    accounts,
    running,
    title: running ? `Logging in to ${running.label} on ${name}` : missing,
    /** The title where the running login is told in its own line. */
    missing,
    /** The same where the device is already named. */
    needs: running ? `Logging in to ${running.label}` : needs,
    /** The tool is not installed there: a login waits for it, so no card offers one. */
    toolMissing: !!need.tool_missing,
    /** The device is the one this app's daemon runs on, where Install can put the tool in. */
    here: !!device?.self,
    /** Why no login can start there now. */
    offline: device && !device.online ? `${name} is offline` : undefined,
    failed: failed && !running ? `Login failed: ${failed.reason ?? ''}` : undefined,
  };
}

/** Starts a login, adding the account first when none is named: `added` is told its name, for a retry when its login is then refused. Rejects when the daemon refuses, which the write has told by then. */
export function useLoginStart() {
  const add = useWrite('account.add', 'new');
  const login = useWrite('account.login');
  return {
    busy: add.isPending || login.isPending,
    start: async ({ account, vendor, machine }: LoginAim, added?: (name: string) => void): Promise<LoginStarted> => {
      const name = account ?? (await add.mutateAsync({ vendor })).account;
      if (!account) added?.(name);
      return { account: name, started: await login.mutateAsync({ account: name, machine }) };
    },
  };
}

/** The person's own accounts of the list: the ones they may log in. */
export function useMyAccounts(): Account[] {
  const me = useMe();
  return (useAccounts().data?.accounts ?? []).filter((a) => !a.person || a.person.key === me);
}
