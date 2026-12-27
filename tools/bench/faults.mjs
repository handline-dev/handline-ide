import { execFileSync } from 'node:child_process';
import { randomUUID } from 'node:crypto';
import fs from 'node:fs';
import path from 'node:path';
import { setTimeout as delay } from 'node:timers/promises';
import { listening, until } from '../app-instance.mjs';

function network(state, change) {
  const file = path.join(state().home, 'bench-net.json');
  const before = JSON.parse(fs.readFileSync(file, 'utf8'));
  const write = (value) => {
    const temporary = `${file}.${randomUUID()}.tmp`;
    fs.writeFileSync(temporary, JSON.stringify(value), { mode: 0o600 });
    fs.renameSync(temporary, file);
  };
  write({ ...before, ...change });
  return () => write(before);
}

function daemonPid(state, bin) {
  const lock = path.join(state.home, 'locks', 'daemon.lock');
  const pid = Number(fs.readFileSync(lock, 'utf8').trim());
  if (!Number.isSafeInteger(pid) || pid < 2) throw new Error('invalid daemon pid');
  const command = execFileSync('ps', ['-p', String(pid), '-o', 'command='], { encoding: 'utf8' }).trim();
  const binary = path.resolve(bin, 'handlined');
  if (!command.startsWith(`${binary} `) || !command.includes(`-home ${state.home} `)) throw new Error('daemon pid does not name this bench instance');
  execFileSync('lsof', ['-a', '-p', String(pid), '-t', lock], { stdio: 'ignore' });
  return pid;
}

function descendants(roots) {
  const rows = execFileSync('ps', ['-axo', 'pid=,ppid='], { encoding: 'utf8' }).trim().split('\n')
    .map((line) => line.trim().split(/\s+/).map(Number));
  const found = new Set(roots);
  let changed = true;
  while (changed) {
    changed = false;
    for (const [pid, parent] of rows) if (found.has(parent) && !found.has(pid)) { found.add(pid); changed = true; }
  }
  return [...found];
}

function startedAt(pid) {
  try { return execFileSync('ps', ['-p', String(pid), '-o', 'lstart='], { encoding: 'utf8' }).trim(); }
  catch { return ''; }
}

export function faults({ name, state, invoke, bin, base, slot, slots, addresses, app, rpc, node, local, teamHome, board }) {
  let wake;
  const mode = (value) => () => network(state, { mode: value });
  const accountFolder = async (account, master) => {
    const machine = await node();
    return machine === await master.node() ? account : master.local('bench-login-folder', account, machine);
  };
  const accountFault = async (account, master, action, minutes) => {
    if (!master) throw new Error('the board device is required');
    const folder = await accountFolder(account, master);
    await local('bench-account-fault', folder, action, ...(minutes === undefined ? [] : [String(minutes)]));
  };
  const login = async (account, { from, master = board() } = {}) => {
    const caller = from?.rpc ?? rpc;
    const started = await caller('account.login', { account, machine: await node(), request_id: randomUUID() });
    await caller('account.login_code', { login_id: started.login_id, code: 'bench-code', request_id: randomUUID() });
    await until(`login ${account}`, 30_000, async () => {
      const result = await caller('accounts.list');
      const row = result.accounts.find((entry) => entry.name === account || entry.id === account);
      if (row?.login?.state === 'failed') throw new Error(row.login.reason || 'login failed');
      return row?.login?.state === 'done';
    });
    return () => accountFault(account, master, 'logout');
  };
  return {
    offline: mode('offline'), relayOnly: mode('relay-only'), online: mode('online'),
    slow: (settings) => network(state, settings),
    logout: async (account, options = {}) => { await accountFault(account, options.master ?? board(), 'logout'); return () => login(account, options); },
    login,
    offlineLogin: async (account, { master = board() } = {}) => {
      const folder = await accountFolder(account, master);
      await local('bench-offline-login', folder);
      return () => accountFault(account, master, 'logout');
    },
    wall: async (account, { master = board(), resetInMinutes = 30 } = {}) => { await accountFault(account, master, 'wall', resetInMinutes); return () => accountFault(account, master, 'clear'); },
    lift: async (account, { master = board(), resetInMinutes = 30 } = {}) => { await accountFault(account, master, 'clear'); return () => accountFault(account, master, 'wall', resetInMinutes); },
    async killDaemon() {
      const home = await teamHome();
      const pid = daemonPid({ ...state(), home }, bin);
      process.kill(pid, 'SIGKILL');
      return () => until('the app to restart its daemon', 30_000, () => {
        try { return daemonPid({ ...state(), home }, bin) !== pid; } catch { return false; }
      });
    },
    async stopDaemon() {
      if (await teamHome() !== state().home) throw new Error('the joined team is not in this app’s own home');
      const result = await app('window.handline.stopDaemon()');
      if (!result.ok) throw new Error(result.message);
      return async () => {
        const started = await app('window.handline.startDaemon()');
        if (!started.ok) throw new Error(started.message);
      };
    },
    quitApp() {
      invoke('stop', '--name', name, '--keep-home');
      return () => this.openApp();
    },
    openApp() {
      invoke('start', '--name', name, '--home', state().home, '--slot', String(slot), '--slots', String(slots), '--account-server', base,
        '--bench-bin', bin, '--bench-addresses', addresses.join(','), '--no-build');
      return () => this.quitApp();
    },
    async sleep() {
      if (wake) throw new Error(`${name} is already asleep`);
      const current = state();
      const appPids = listening(current.debugPort).map(Number);
      if (appPids.length !== 1) throw new Error('cannot identify the bench app');
      const command = execFileSync('ps', ['-p', String(appPids[0]), '-o', 'command='], { encoding: 'utf8' });
      if (!command.includes('Electron')) throw new Error('debug port does not belong to Electron');
      const team = await teamHome();
      const daemonPids = [...new Set([daemonPid(current, bin), daemonPid({ ...current, home: team }, bin)])];
      const pids = descendants([...appPids, ...daemonPids]);
      const online = network(state, { mode: 'offline' });
      const sleepMarker = path.join(current.home, 'bench-sleep');
      try { fs.writeFileSync(sleepMarker, ''); } catch (error) { online(); throw error; }
      await delay(100);
      const stopped = [];
      const resume = () => { for (const item of stopped) if (item.started && startedAt(item.pid) === item.started) { try { process.kill(item.pid, 'SIGCONT'); } catch {} } };
      try { for (const pid of pids) { const started = startedAt(pid); if (!started) throw new Error('a bench process exited'); process.kill(pid, 'SIGSTOP'); stopped.push({ pid, started }); } }
      catch (error) { resume(); online(); fs.rmSync(sleepMarker, { force: true }); throw error; }
      wake = async () => { resume(); await delay(100); online(); fs.rmSync(sleepMarker, { force: true }); wake = undefined; };
      return wake;
    },
    async wake() { if (!wake) throw new Error(`${name} is not asleep`); await wake(); return () => this.sleep(); },
  };
}
