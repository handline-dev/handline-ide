import { execFileSync, spawn } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import { randomUUID } from 'node:crypto';
import net from 'node:net';
import path from 'node:path';
import { devices, moveBoard, people, setup } from '../bench/setup.mjs';
import { until } from '../bench/wait.mjs';
import { Leak } from '../bench/results.mjs';

export { devices, people };

const git = (...args) => execFileSync('git', args, { env: { PATH: process.env.PATH, GIT_CONFIG_NOSYSTEM: '1', GIT_CONFIG_GLOBAL: '/dev/null' }, stdio: 'ignore' });

const freePort = () => new Promise((resolve, reject) => {
  const probe = net.createServer().once('error', reject).listen(0, '127.0.0.1', () => {
    const { port } = probe.address();
    probe.close(() => resolve(port));
  });
});

// A scratch workspace gets a remote a shared device can clone from (a local path is never copied): a bare copy served over git://.
async function publish(servers, name, folder) {
  const bare = `${folder}.git`;
  git('clone', '--quiet', '--bare', folder, bare);
  const port = await freePort();
  servers.push(spawn('git', ['daemon', '--reuseaddr', '--listen=127.0.0.1', `--port=${port}`, `--base-path=${path.dirname(bare)}`, '--export-all', '--enable=receive-pack', bare],
    { env: { PATH: process.env.PATH, GIT_CONFIG_NOSYSTEM: '1', GIT_CONFIG_GLOBAL: '/dev/null' }, stdio: 'ignore' }));
  git('-C', folder, 'remote', 'add', 'origin', `git://127.0.0.1:${port}/${path.basename(bare)}`);
  await until(`${name} remote answers`, 15_000, () => { try { git('-C', folder, 'fetch', '--quiet', 'origin'); return true; } catch { return false; } });
  git('-C', folder, 'branch', '--set-upstream-to=origin/main', 'main');
}

export async function run(context) {
  const servers = [];
  try { await scenario(context, servers); } finally { for (const server of servers) server.kill('SIGTERM'); }
}

// type types a line at an agent's terminal, once the agent's own turn is no longer typing there.
const type = (who, agent, line) => until(`${who.name} types at ${agent}`, 90_000, async () => {
  try { await who.typeTerminal(agent, line); return true; } catch (error) {
    if (/someone else is typing/.test(error.message)) return false;
    throw error;
  }
});

// boardRead is one value of the main computer's board, read from its file: the Mini's own window is a runner's and is not paired.
function boardRead(context, query) {
  const instance = JSON.parse(fs.readFileSync(path.join(process.env.HANDLINE_HOME ?? path.join(os.homedir(), '.handline'), 'app-instances', `${path.basename(context.root)}--Mini.json`), 'utf8'));
  return execFileSync('sqlite3', ['-readonly', path.join(instance.home, 'db.sqlite'), query], { encoding: 'utf8' }).trim();
}

async function scenario(context, servers) {
  const { step, expect } = context;
  const { owner, member, mini } = await setup(context, { publish: (name, folder) => publish(servers, name, folder) });
  await step('The Mini runs the board.', () => moveBoard(context, owner, mini));
  const give = async (who, agent, title, extra = {}) =>
    (await who.rpc('task.new', { owner: agent, title, body: 'Do the shared task.', time_box: '1h', request_id: randomUUID(), ...extra })).task;

  await step('Both workspaces are known to be copyable from their remotes.', async () => {
    await until('the main computer holds every workspace remote', 120_000, () => boardRead(context, "SELECT COUNT(*) FROM workspaces WHERE origins != '{}'") === '3');
  });

  await step('The agents hold no session yet, so a new task is placed.', async () => {
    for (const [who, agent] of [[owner, 'a2'], [member, 'a3']]) await who.rpc('session.stop', { agent, mode: 'close', fresh: true, request_id: randomUUID() });
  });

  const tasks = [];
  await step('Ana and Ben each give a task, and both start on the Mini.', async () => {
    for (const [who, agent] of [[owner, 'bench-ana'], [member, 'bench-ben']]) {
      tasks.push({ who, id: await give(who, agent, `${who.name} shared task`) });
    }
    const mini = await context.device('Mini').node();
    await Promise.all(tasks.map((task) => until(`task ${task.id} runs on Mini`, 240_000, async () => { // the copy of its workspace comes first
      const acting = (await task.who.rpc('task.get', { task: task.id })).acting;
      return boardRead(context, `SELECT COUNT(*) FROM agent_state WHERE agent = '${acting}' AND node = '${mini}' AND terminal != '' AND current_task = ${task.id}`) === '1';
    })));
  });

  // The fake CLI runs no sandbox, so the refusal itself is shown by a live check with a real CLI; here the bench asserts that the launch
  // handed each session the wall: the other person's folder is in the list of folders it may not read, and its own is not.
  await step('Each session on the Mini is told not to read the other person’s folder.', async () => {
    let asked = 0;
    const hides = async (who, task, person) => {
      const tag = `WALL${++asked}`;
      const agent = (await who.rpc('task.get', { task: task.id })).acting;
      await type(who, agent, `sh printf '${tag}:%s:\\n' "$(printf '%s\\n' "$HANDLINE_FAKE_DENY_READ" | grep -c '/people/${person}$')"`);
      return until(`${who.name}: the wall of ${person}`, 30_000, async () => (await who.terminal(agent)).text.match(new RegExp(`${tag}:(\\d+):`))?.[1]);
    };
    if (await hides(member, tasks[1], 'p1') !== '1') throw new Leak('Ana’s folder is not in the list Ben’s session was launched with');
    if (await hides(owner, tasks[0], 'p2') !== '1') throw new Leak('Ben’s folder is not in the list Ana’s session was launched with');
    if (await hides(member, tasks[1], 'p2') !== '0') throw new Error('Ben’s own folder is in the list of his session');
  });

  await step('A task Ana assigns to This device runs on her MacBook.', async () => {
    await owner.rpc('task.discard', { task: tasks[0].id, reason: 'done with the shared task', request_id: randomUUID() });
    const id = await give(owner, 'bench-ana', 'Ana laptop task', { this_device: true });
    await expect.task(owner, id).runsOn('AnaLaptop');
  });

  await step('The not-logged-in wait passes once Ana logs in on the Mini.', async () => {
    await owner.rpc('session.stop', { agent: 'a1', mode: 'close', fresh: true, request_id: randomUUID() }); // no session under way, so the task is placed
    await mini.fault.logout('ana-fake', { from: owner, master: mini });
    const id = await give(owner, 'bench', 'Ana waiting task');
    await until('the login wait is shown', 60_000, async () => /not logged in/i.test((await owner.rpc('task.get', { task: id })).status?.text ?? ''));
    await mini.fault.login('ana-fake', { from: owner, master: mini });
    await expect.task(owner, id).runsOn('Mini');
  });
}
