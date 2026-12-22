import { execFile } from 'node:child_process';
import os from 'node:os';
import { promisify } from 'node:util';
import { app, ipcMain, shell } from 'electron';
import type { ShellCluster } from '@handline/app-core/shared';
import { isAccountTeamId } from '#src/account-team.ts';
import { AppAccount, type AccountCommands, type AccountTeam } from '#src/account.ts';
import { openWithApproval } from '#src/account-approval.ts';
import { CHANNELS, fromWindow } from '#src/bridge.ts';
import { browserSignIn } from '#src/browser-signin.ts';
import { engineEnv } from '#src/engine-cmd.ts';
import type { SettingsFile } from '#src/mode.ts';

export function serveAccount(o: {
  hl: string;
  home: string;
  origin: string;
  server: string;
  file: SettingsFile;
  listed: () => ShellCluster[];
  adopt: (id: string) => Promise<unknown>;
  openOwner: (open: (useOwnHome: boolean) => Promise<AccountTeam>) => Promise<AccountTeam>;
  fake?: AccountCommands;
}): () => void {
  const call = <T>(request: Record<string, string | undefined>) => callAccount<T>(o.hl, o.home, request);
  const account = new AppAccount({
    file: o.file,
    session: () => call({ action: 'session' }),
    browser: async (wait) =>
      browserSignIn({ server: o.server, device: await computerName(), open: (url) => shell.openExternal(url), wait }),
    redeem: (code, verifier) => call({ action: 'signIn', server: o.server, code, verifier }),
    open: (id) => call({ action: 'open', id }),
    begin: ({ id, owner, show, signal }) => {
      const open = (useOwnHome: boolean) => openWithApproval(o, { id, useOwnHome }, { show, signal });
      return owner ? o.openOwner(open) : open(false);
    },
    signOut: () => call({ action: 'signOut' }),
    listed: o.listed,
    adopt: o.adopt,
  });
  const commands = o.fake ?? account;
  const bad = { ok: false, code: 'bad_request' } as const;
  ipcMain.handle(CHANNELS.account, (event, request: unknown) => {
    if (!fromWindow(event, o.origin)) return bad;
    const { action, id } = (request ?? {}) as { action?: unknown; id?: unknown };
    if (action === 'open') return id === undefined || (typeof id === 'string' && isAccountTeamId(id)) ? commands.open(id) : bad;
    switch (action) {
      case 'session':
      case 'signIn':
      case 'cancelSignIn':
      case 'signOut':
      case 'waitForApproval':
      case 'cancelApproval':
        return commands[action]();
      default:
        return bad;
    }
  });
  app.on('before-quit', () => void commands.cancelApproval());
  return () => {
    if (!o.fake) account.resume();
  };
}

async function computerName(): Promise<string> {
  const result = await promisify(execFile)('/usr/sbin/scutil', ['--get', 'ComputerName'], { timeout: 2000 }).catch(() => null);
  return result?.stdout.trim() || os.hostname().split('.')[0];
}

function callAccount<T>(hl: string, home: string, request: Record<string, string | undefined>): Promise<T> {
  return new Promise((resolve, reject) => {
    const child = execFile(hl, ['device', 'app-account'], { env: engineEnv(home), timeout: 100_000 }, (error, stdout) => {
      if (error) return reject(new Error('Account command failed'));
      try {
        resolve(JSON.parse(stdout) as T);
      } catch {
        reject(new Error('Invalid account command response'));
      }
    });
    child.stdin?.on('error', reject);
    child.stdin?.end(JSON.stringify(request));
  });
}

export const FAKE_ACCOUNT_TEAM = '54d1776b-335d-426a-a9f5-55aecc0b1ed6';

export function fakeAccount(listed: () => ShellCluster[], keep: (cluster: ShellCluster) => void): AccountCommands {
  let signedIn = false;
  const account = {
    email: 'member@example.com',
    provider: 'github',
    clusters: [{ id: FAKE_ACCOUNT_TEAM, owner: false, person: 'p1' }],
  };
  return {
    session: async () => ({ ok: true, account: signedIn ? account : null }),
    signIn: async () => {
      signedIn = true;
      return { ok: true, account };
    },
    cancelSignIn: async () => ({ ok: true }),
    open: async (id = FAKE_ACCOUNT_TEAM) => {
      if (!signedIn) return { ok: false, code: 'signed_out' };
      const [board] = listed();
      if (id !== FAKE_ACCOUNT_TEAM || !board) return { ok: false, code: 'no_team' };
      const existing = listed().find((cluster) => cluster.id === id);
      if (!existing) keep({ ...board, id, master: false });
      return { ok: true, status: !board.reachable ? 'offline' : existing ? 'already_joined' : 'ready', id };
    },
    signOut: async () => {
      signedIn = false;
      return { ok: true };
    },
    waitForApproval: async () => ({ ok: false, code: 'cancelled' }),
    cancelApproval: async () => ({ ok: true }),
  };
}
