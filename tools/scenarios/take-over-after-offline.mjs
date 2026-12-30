import { randomUUID } from 'node:crypto';
import { execFileSync, spawnSync } from 'node:child_process';
import { setTimeout as sleep } from 'node:timers/promises';
import fs from 'node:fs';
import path from 'node:path';
import { devices, people, setup, moveBoard, checkMovedDoor } from '../bench/setup.mjs';
import { until } from '../bench/wait.mjs';
import { publish } from './shared-devices.mjs';

export { devices, people };

const git = (folder, ...args) => execFileSync('git', ['-C', folder, ...args], { encoding: 'utf8' }).trim();
const sql = (file, query) => execFileSync('sqlite3', ['-readonly', file, query], { encoding: 'utf8' }).trim();
const quoted = (value) => `'${value.replaceAll("'", "''")}'`;

function configureIdentity(root, folder) {
  for (const key of ['user.name', 'user.email']) {
    let value;
    try { value = git(root, 'config', '--get', key); }
    catch (error) {
      if (key !== 'user.name') throw error;
      value = execFileSync('gh', ['api', 'user', '--jq', '.login'], { encoding: 'utf8' }).trim();
    }
    const result = spawnSync('git', ['-C', folder, 'config', '--local', key, value], { stdio: 'ignore' });
    if (result.status !== 0) throw new Error(`could not configure the scratch repository's ${key}`);
  }
}

async function type(device, agent, line) {
  await until(`${device.name} types at ${agent}`, 90_000, async () => {
    try { await device.typeTerminal(agent, line); return true; }
    catch (error) { if (/someone else is typing/.test(error.message)) return false; throw error; }
  });
}

async function terminalValue(device, agent, label, command, pattern) {
  await type(device, agent, `sh ${command}`);
  return until(label, 60_000, async () => (await device.terminal(agent)).text.match(pattern)?.[1]);
}

function alive(pid) {
  try { process.kill(pid, 0); return true; }
  catch (error) { if (error.code === 'ESRCH') return false; throw error; }
}

function fakeSessions(config, cwd) {
  const folder = path.join(config, 'sessions');
  try {
    return fs.readdirSync(folder).filter((name) => /^\d+\.json$/.test(name)).map((name) => {
      const record = JSON.parse(fs.readFileSync(path.join(folder, name), 'utf8'));
      return { ...record, pid: Number(name.slice(0, -5)) };
    }).filter((record) => record.cwd === cwd && alive(record.pid));
  } catch (error) { if (error.code === 'ENOENT') return []; throw error; }
}

export async function run(context) {
  const servers = [];
  try { await scenario(context, servers); }
  finally { for (const server of servers) server.kill('SIGTERM'); }
}

async function scenario(context, servers) {
  const { step, expect } = context;
  const repos = new Map();
  const { owner, mini } = await setup(context, { publish: async (name, folder) => {
    await publish(servers, name, folder);
    repos.set(name, folder);
  } });
  const ownerHome = await owner.teamHome();
  const beforeBoard = path.join(ownerHome, 'db.sqlite');
  const beforeAgent = sql(beforeBoard, "SELECT 'a' || a.id FROM agents a JOIN workspaces w ON w.id = a.workspace WHERE w.name = 'bench-ana' ORDER BY a.id LIMIT 1");
  if (!/^[a-zA-Z0-9_-]+$/.test(beforeAgent)) throw new Error('the laptop workspace has no lead agent');
  const beforeDesk = await terminalValue(owner, beforeAgent, 'the original laptop worktree', `printf 'BENCHBEFOREDESK:%s\\n' "$PWD"`, /BENCHBEFOREDESK:(\/[^\s]+)/);
  const fakeConfig = await terminalValue(owner, beforeAgent, 'the fake session folder', `printf 'BENCHFAKECONFIG:%s\\n' "$HANDLINE_FAKE_CONFIG_DIR"`, /BENCHFAKECONFIG:(\/[^\s]+)/);
  const beforeSession = await until('the original laptop session', 60_000, () => {
    const sessions = fakeSessions(fakeConfig, beforeDesk);
    return sessions.length === 1 ? sessions[0] : null;
  });
  const move = await step('The Mini becomes the main computer.', () => moveBoard(context, owner, mini));
  await step.diagnostic('AnaLaptop reaches the main computer on its own door.', () => checkMovedDoor(owner, mini, move));
  let task, agent, desk, oldSession, savedHead, previousClaim, branchHeads;
  const title = 'Continue after the laptop goes offline';
  const miniHome = await mini.teamHome();
  const board = path.join(miniHome, 'db.sqlite');
  const sessions = () => JSON.parse(fs.readFileSync(path.join(ownerHome, 'runner.json'), 'utf8'));
  await step('Ana assigns the task to her laptop.', async () => {
    try {
      task = (await owner.rpc('task.new', { owner: 'bench-ana', title, body: 'Work on the task.', time_box: '1h', this_device: true, request_id: randomUUID() })).task;
    } catch (error) { throw new Error(`AnaLaptop task.new: ${error.message}`, { cause: error }); }
    if (!Number.isSafeInteger(task) || task <= 0) throw new Error('the new task has no id');
    try { await expect.task(mini, task).runsOn('AnaLaptop'); }
    catch (error) { throw new Error(`Mini reads the new task: ${error.message}`, { cause: error }); }
    agent = (await mini.rpc('task.get', { task })).acting;
    if (!/^[a-zA-Z0-9_-]+$/.test(agent ?? '')) throw new Error('the task has no usable acting agent');
    if (agent !== beforeAgent) throw new Error('the task was assigned to a different agent');
    if (sql(board, 'SELECT COUNT(*) FROM devices') !== '3') throw new Error('the board does not have exactly three devices');
  });
  await step('Ana commits work and leaves a handoff on her laptop.', async () => {
    desk = await terminalValue(owner, agent, 'the laptop worktree', `printf 'BENCHDESK:%s\\n' "$PWD"`, /BENCHDESK:(\/[^\s]+)/);
    const currentSessions = fakeSessions(fakeConfig, beforeDesk);
    if (desk !== beforeDesk || currentSessions.length !== 1 || currentSessions[0].pid !== beforeSession.pid || currentSessions[0].sessionId !== beforeSession.sessionId) {
      throw new Error('the laptop session did not continue through the main computer move');
    }
    const relative = path.relative(owner.testRoot(), fs.realpathSync(desk));
    if (relative.startsWith('..') || path.isAbsolute(relative)) throw new Error('the worktree is outside the isolated test home');
    configureIdentity(context.root, desk);
    savedHead = await terminalValue(owner, agent, 'the laptop commit',
      `printf 'committed work\\n' > takeover-committed.txt && git add takeover-committed.txt && git commit -qm 'bench work' && printf 'BENCHHEAD:%s\\n' "$(git rev-parse HEAD)"`, /BENCHHEAD:([0-9a-f]{40})/);
    previousClaim = Number(sql(board, `SELECT claim FROM tasks WHERE id = ${task}`));
    if (!Number.isSafeInteger(previousClaim) || previousClaim < 0) throw new Error('the task has no claim');
    await until('the main computer has the commit', 180_000, () => sql(board,
      `SELECT COUNT(*) FROM task_refs WHERE task = ${task} AND claim = ${previousClaim} AND sha = '${savedHead}'`) === '1');
    const note = path.join('agents', agent, 'handoff.md');
    fs.appendFileSync(path.join(ownerHome, note), '\nbench-handoff-marker\n');
    await until('the handoff reaches the main computer', 180_000, () => {
      try { return fs.readFileSync(path.join(miniHome, note), 'utf8').includes('bench-handoff-marker'); }
      catch (error) { if (error.code === 'ENOENT') return false; throw error; }
    });
    oldSession = await until('the laptop session is recorded', 60_000, () => sessions()[agent]);
    if (!oldSession.pid || !oldSession.handle) throw new Error('the old session has no process or terminal');
    branchHeads = git(`${repos.get('bench-ana')}.git`, 'for-each-ref', '--format=%(refname):%(objectname)', 'refs/heads');
    fs.writeFileSync(path.join(desk, 'takeover-uncommitted.txt'), 'uncommitted work\n');
  });
  const restore = owner.fault.offline();
  try {
    await step('Ana sees the laptop task waiting offline on the Mini.', async () => {
      if (await mini.shown('Back to app')) await mini.click('Back to app');
      await until('Ana opens Tasks on the Mini', 30_000, async () => { await mini.click('Tasks'); return true; });
      await until('Ana sees all requests on the Mini', 30_000, async () => { await mini.click('All'); return true; });
      await until('Ana opens the task on the Mini', 30_000, async () => { await mini.click(title); return true; });
      await until('the task shows its offline device and Take over', 180_000, async () => {
        const text = await mini.text();
        return text.includes('AnaLaptop') && /Offline(?: since|, waiting)/.test(text) && text.includes('Take over');
      });
      await expect.task(mini, task).runsOn('AnaLaptop', { settleMs: 10_000 });
    });
    let lateHead;
    await step('The disconnected laptop makes a later commit.', async () => {
      fs.writeFileSync(path.join(desk, 'takeover-late.txt'), 'late work\n');
      const env = { PATH: process.env.PATH, HOME: ownerHome, GIT_CONFIG_NOSYSTEM: '1', GIT_CONFIG_GLOBAL: '/dev/null', HANDLINE_HOME: ownerHome };
      execFileSync('git', ['-C', desk, 'add', 'takeover-late.txt'], { env, stdio: 'ignore' });
      execFileSync('git', ['-C', desk, 'commit', '-qm', 'late bench work'], { env, stdio: 'ignore', timeout: 30_000 });
      lateHead = git(desk, 'rev-parse', 'HEAD');
      if (lateHead === savedHead) throw new Error('the late commit did not change HEAD');
    });
    await step('Ana takes the task over on the Mini.', async () => {
      await until('the offline task action is visible', 30_000, () => mini.app(`(() => {
        const button = [...document.querySelectorAll('button')].find((item) => item.innerText.trim() === 'Take over');
        if (!button) return false;
        button.scrollIntoView({ block: 'center' });
        return true;
      })()`));
      await sleep(1000);
      await mini.click('Take over');
      await until('the takeover dialog opens', 30_000, () => mini.app(`!!document.querySelector('[role="dialog"] button[aria-haspopup="menu"]')`));
      await sleep(1000);
      await mini.app(`document.querySelector('[role="dialog"] button[aria-haspopup="menu"]').click()`);
      await until('the Mini is offered in the device menu', 30_000, () => mini.app(`(() => {
        const item = [...document.querySelectorAll('[role="menuitem"]')].find((entry) => entry.innerText.includes('Mini'));
        if (!item) return false;
        item.click();
        return true;
      })()`));
      await sleep(1000);
      await until('the takeover is confirmed', 30_000, () => mini.app(`(() => {
        const button = [...document.querySelectorAll('[role="dialog"] button')].find((item) => item.innerText.trim() === 'Take over');
        if (!button || button.disabled) return false;
        button.click();
        return true;
      })()`));
      await expect.task(mini, task).runsOn('Mini');
      const actual = await terminalValue(mini, agent, 'the Mini worktree commit',
        `printf 'BENCHTAKEN:%s\\n' "$(git rev-parse HEAD)"`, /BENCHTAKEN:([0-9a-f]{40})/);
      if (actual !== savedHead || actual === lateHead) throw new Error('the Mini did not start at the copied commit');
      if (sql(board, `SELECT sha FROM task_refs WHERE task = ${task} AND claim = ${previousClaim}`) !== savedHead) {
        throw new Error('the old claim did not keep the copied commit');
      }
      if (!fs.readFileSync(path.join(miniHome, 'agents', agent, 'handoff.md'), 'utf8').includes('bench-handoff-marker')) {
        throw new Error('the handoff was not present on the Mini');
      }
    });
    restore();
    await step('The laptop returns, stops its old session, and keeps its uncommitted edit.', async () => {
      await until('the old laptop session stops', 180_000, () => {
        const current = sessions()[agent];
        return (!current || current.stopped || current.pid !== oldSession.pid) && !alive(oldSession.pid);
      });
      await expect.task(mini, task).runsOn('Mini', { settleMs: 10_000 });
      const placed = sql(board, `SELECT node FROM agent_state WHERE agent = ${quoted(agent)} AND COALESCE(terminal, '') != ''`);
      if (placed !== await mini.node()) throw new Error('the board does not place the open session on the Mini');
      if (sql(board, `SELECT COUNT(*) FROM node_sessions WHERE agent = ${quoted(agent)}`) !== '0') {
        throw new Error('the laptop session is still recorded on a runner');
      }
      if (fs.readFileSync(path.join(desk, 'takeover-uncommitted.txt'), 'utf8') !== 'uncommitted work\n' ||
          !git(desk, 'status', '--porcelain').includes('?? takeover-uncommitted.txt')) throw new Error('the laptop lost its uncommitted edit');
      if (git(`${repos.get('bench-ana')}.git`, 'for-each-ref', '--format=%(refname):%(objectname)', 'refs/heads') !== branchHeads) {
        throw new Error('the takeover pushed a branch to the scratch remote');
      }
      const actual = await terminalValue(mini, agent, 'the Mini still has the copied commit',
        `printf 'BENCHSTILL:%s\\n' "$(git rev-parse HEAD)"`, /BENCHSTILL:([0-9a-f]{40})/);
      if (actual !== savedHead) throw new Error('the returning laptop changed the Mini worktree');
    });
  } finally { restore(); }
}
