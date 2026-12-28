import { execFileSync, spawn, spawnSync } from 'node:child_process';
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
const homeOf = (context, device) => JSON.parse(fs.readFileSync(path.join(process.env.HANDLINE_HOME ?? path.join(os.homedir(), '.handline'), 'app-instances', `${path.basename(context.root)}--${device}.json`), 'utf8')).home;
const sqlite = (file, query) => execFileSync('sqlite3', ['-readonly', file, query], { encoding: 'utf8' }).trim();
const boardRead = (context, query) => sqlite(path.join(homeOf(context, 'Mini'), 'db.sqlite'), query);
// storeRead is one value of a person's store on the Mini, read from its file (the person's folder is p1 for Ana and p2 for Ben).
const storeRead = (context, person, query) => sqlite(path.join(homeOf(context, 'Mini'), 'people', person, 'store.sqlite'), query);

async function scenario(context, servers) {
  const { step, expect } = context;
  const { owner, member, mini } = await setup(context, { publish: (name, folder) => publish(servers, name, folder) });
  await step('The Mini runs the board.', () => moveBoard(context, owner, mini));
  const give = async (who, agent, title, extra = {}) =>
    (await who.rpc('task.new', { owner: agent, title, body: 'Do the shared task.', time_box: '1h', request_id: randomUUID(), ...extra })).task;

  await step('Both workspaces are known to be copyable from their remotes.', async () => {
    await until('the main computer holds every workspace remote', 120_000, () => boardRead(context, "SELECT COUNT(*) FROM workspaces WHERE origins != '{}'") === '3');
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

  // A person's chat with an agent and their accounts' usage are kept in their own store on the Mini: the board's file holds none of it, and
  // the other person's app and reads show none either.
  await step('Ana’s and Ben’s chats and usage are in their own stores, not on the board and not on the other’s side.', async () => {
    const said = { 'bench-ana': 'ana-private-line', 'bench-ben': 'ben-private-line' };
    await owner.rpc('chat.send', { agent: 'bench-ana', body: said['bench-ana'], request_id: randomUUID() });
    await member.rpc('chat.send', { agent: 'bench-ben', body: said['bench-ben'], request_id: randomUUID() });
    const kept = (person, line) => storeRead(context, person, `SELECT COUNT(*) FROM requests WHERE body = '${line}'`);
    await until('both chats reach their stores', 60_000, () => kept('p1', said['bench-ana']) === '1' && kept('p2', said['bench-ben']) === '1');
    if (kept('p1', said['bench-ben']) !== '0') throw new Leak('Ben’s chat is in Ana’s store');
    if (kept('p2', said['bench-ana']) !== '0') throw new Leak('Ana’s chat is in Ben’s store');
    if (boardRead(context, "SELECT COUNT(*) FROM board_requests WHERE body LIKE '%-private-line'") !== '0') throw new Leak('a chat line is on the board');
    if (boardRead(context, "SELECT COUNT(*) FROM main.sqlite_master WHERE name IN ('usage_samples', 'token_calls', 'transcript_events', 'prompt_blocks', 'session_starts')") !== '0') {
      throw new Leak('the board still holds a table of usage or of a session’s records');
    }
    await until('Ana’s usage is in her store', 120_000, () => Number(storeRead(context, 'p1', "SELECT COUNT(*) FROM usage_samples WHERE account = 'ana-fake'")) > 0);
    if (storeRead(context, 'p2', "SELECT COUNT(*) FROM usage_samples WHERE account = 'ana-fake'") !== '0') throw new Leak('Ana’s usage is in Ben’s store');
    if (!JSON.stringify(await owner.rpc('chat.page', { agent: 'bench-ana', limit: 100 })).includes(said['bench-ana'])) throw new Error('Ana cannot read her own chat');
    const benSees = async (agent, line) => { // a refusal or an empty page both show nothing
      try { return JSON.stringify(await member.rpc('chat.page', { agent, limit: 100 })).includes(line); } catch { return false; }
    };
    if (await benSees('bench-ana', said['bench-ana'])) throw new Leak('Ben can read Ana’s chat');
    if (!await benSees('bench-ben', said['bench-ben'])) throw new Error('Ben cannot read his own chat');
    const onBensLaptop = spawnSync('grep', ['-rl', '--', said['bench-ana'], homeOf(context, 'BenLaptop')], { encoding: 'utf8' }); // status 1: no file holds it
    if (onBensLaptop.status !== 1) throw new Leak(`Ana’s chat is on Ben’s laptop: ${onBensLaptop.stdout.trim() || onBensLaptop.stderr.trim()}`);
  });

  await step('A task Ana assigns to This device runs on her MacBook.', async () => {
    await owner.rpc('task.discard', { task: tasks[0].id, reason: 'done with the shared task', request_id: randomUUID() });
    const id = await give(owner, 'bench-ana', 'Ana laptop task', { this_device: true });
    await expect.task(owner, id).runsOn('AnaLaptop');
  });

  await step('The not-logged-in wait passes once Ana logs in on the Mini.', async () => {
    // A session already running keeps its login, so the task is typed into it: the wait shows for a session that has to start.
    await owner.rpc('session.stop', { agent: 'a1', mode: 'close', fresh: true, request_id: randomUUID() });
    await mini.fault.logout('ana-fake', { from: owner, master: mini });
    const id = await give(owner, 'bench', 'Ana waiting task');
    await until('the login wait is shown', 60_000, async () => /not logged in/i.test((await owner.rpc('task.get', { task: id })).status?.text ?? ''));
    await mini.fault.login('ana-fake', { from: owner, master: mini });
    await expect.task(owner, id).runsOn('Mini');
  });
}
