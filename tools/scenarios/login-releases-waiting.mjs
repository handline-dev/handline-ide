import { createHash, randomUUID } from 'node:crypto';
import { execFileSync } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import { devices, people, setup } from '../bench/setup.mjs';
import { until } from '../bench/wait.mjs';
import { publish } from './shared-devices.mjs';

export { devices, people };

export async function run(context) {
  const servers = [];
  try { await scenario(context, servers); } finally { for (const server of servers) server.kill('SIGTERM'); }
}

function eventMark(board) {
  return Number(execFileSync('sqlite3', ['-readonly', board, 'SELECT COALESCE(MAX(id), 0) FROM events'], { encoding: 'utf8' }).trim());
}

async function closeForLogin(owner, agent) {
  const result = await until(`${agent} can close for login`, 30_000, async () => {
    try {
      await owner.rpc('session.stop', { agent, mode: 'close', fresh: true, request_id: randomUUID() });
      return true;
    } catch (error) {
      if (error.gate === 'terminal_lock' || /^Error: terminal_lock:/.test(error.message)) return false;
      return error;
    }
  });
  if (result !== true) throw result;
}

async function logoutOnMini(owner, mini) {
  const node = await mini.node();
  await mini.fault.logout('ana-fake', { from: owner });
  await until('the board sees the Mini logout', 60_000, async () => {
    const accounts = (await owner.rpc('accounts.list')).accounts;
    const account = accounts.find((entry) => entry.name === 'ana-fake');
    return Array.isArray(account?.machines) && !account.machines.includes(node);
  });
}

// A fake launch writes its own evidence beside its transcript, on the isolated Mini. It contains task IDs and hashes, never prompt text.
export function fakeProof(root, launch) {
  if (!launch?.session || !path.isAbsolute(launch.transcript ?? '')) return null;
  const transcript = path.parse(launch.transcript);
  if (path.basename(transcript.dir) !== 'sessions' || !/^\d+$/.test(transcript.name) || transcript.ext !== '.jsonl') return null;
  try {
    const file = fs.realpathSync(path.join(transcript.dir, `${transcript.name}.proof.jsonl`));
    const relative = path.relative(root, file);
    if (!relative || relative.startsWith(`..${path.sep}`) || path.isAbsolute(relative)) return null;
    const rows = fs.readFileSync(file, 'utf8').split('\n').flatMap((line) => {
      try { return line ? [JSON.parse(line)] : []; } catch { return []; }
    });
    const start = rows.find((row) => row.kind === 'start' && row.session === launch.session && Number.isSafeInteger(row.at) && Array.isArray(row.tasks));
    return start ? { start, completed: rows.filter((row) => row.kind === 'completed') } : null;
  } catch { return null; }
}

async function startedOnMini(owner, mini, task, board, mark, began, timeout = 30_000, requireStop = false, message = '') {
  const node = await mini.node();
  const root = fs.realpathSync(path.dirname(await mini.testRoot()));
  const messageHash = message ? createHash('sha256').update(message).digest('hex') : '';
  let last = '';
  await until(`${task.agent} starts its task on Mini`, Math.max(1, timeout - (Date.now() - began)), async () => {
    const current = await owner.rpc('task.get', { task: task.id });
    const agents = (await owner.rpc('agents.list')).agents;
    const agent = agents.find((entry) => entry.key === current.acting || entry.name === current.acting);
    if (!/^[a-zA-Z0-9_-]+$/.test(current.acting ?? '') || agent?.node !== node) return false;
    const terminal = await mini.terminal(current.acting);
    const hasTask = terminal.text.includes(`you own T${task.id} now`);
    if (mark === 0 && !hasTask) {
      const seen = JSON.stringify({ acting: current.acting, taskMessage: hasTask });
      if (seen !== last) { last = seen; console.log(`${task.agent}: ${seen}`); }
      return false;
    }
    const stopped = requireStop ? `AND EXISTS (SELECT 1 FROM events stop WHERE stop.agent = start.agent AND stop.kind = 'Stop' AND json_extract(stop.payload, '$.session_id') = json_extract(start.payload, '$.session_id') AND json_extract(stop.payload, '$.transcript_path') = json_extract(start.payload, '$.transcript_path') AND stop.ts >= start.ts)` : '';
    const query = `SELECT json_extract(start.payload, '$.session_id') AS session, json_extract(start.payload, '$.transcript_path') AS transcript FROM events start JOIN events prompt ON prompt.agent = start.agent AND prompt.kind = 'UserPromptSubmit' AND json_extract(prompt.payload, '$.session_id') = json_extract(start.payload, '$.session_id') WHERE start.agent = '${current.acting}' AND start.kind = 'SessionStart' AND start.id > ${mark} AND start.id = (SELECT MAX(id) FROM events WHERE agent = start.agent AND kind = 'SessionStart') AND json_extract(start.payload, '$.session_id') LIKE 'fake-%' AND json_extract(prompt.payload, '$.prompt_length') > 0 ${stopped} LIMIT 1`;
    const result = execFileSync('sqlite3', ['-readonly', '-json', board, query], { encoding: 'utf8' }).trim();
    const launch = result ? JSON.parse(result)[0] : null;
    const tookPrompt = !!launch?.session;
    const proof = fakeProof(root, launch);
    const hasContext = mark === 0 || !!proof?.start.tasks.includes(`T${task.id}:doing`);
    const afterStart = mark === 0 || proof?.start.at >= began;
    let hasMessage = !message;
    if (message && proof && launch.transcript) {
      const transcript = Buffer.from(launch.transcript).toString('hex').toUpperCase();
      const stops = `SELECT json_extract(payload, '$.reason') FROM events WHERE agent = '${current.acting}' AND kind = 'Stop' AND id > ${mark} AND hex(json_extract(payload, '$.transcript_path')) = '${transcript}'`;
      const reasons = new Set(execFileSync('sqlite3', ['-readonly', board, stops], { encoding: 'utf8' }).trim().split('\n'));
      hasMessage = proof.completed.some((row) => typeof row.turn === 'string' && /^fake-[a-f0-9]{32}$/.test(row.turn) && reasons.has(row.turn) && Array.isArray(row.lines) && row.lines.includes(messageHash));
    }
    const seen = JSON.stringify({ acting: current.acting, onMini: agent?.node === node, task: agent?.task?.id, tookPrompt, hasContext, afterStart, hasMessage });
    if (seen !== last) { last = seen; console.log(`${new Date().toISOString()} +${((Date.now() - began) / 1000).toFixed(1)}s ${task.agent}: ${seen}`); }
    return agent?.node === node && Number(agent.task?.id) === Number(task.id) && tookPrompt && hasContext && afterStart && hasMessage;
  });
  const took = (Date.now() - began) / 1000;
  console.log(`${task.agent} took ${took.toFixed(1)}s`);
  if (took * 1000 > timeout) throw new Error(`${task.agent} took ${took.toFixed(1)}s, over ${timeout / 1000} s`);
}

async function scenario(context, servers) {
  const { step, expect } = context;
  const { owner, mini } = await setup(context, { publish: (name, folder) => publish(servers, name, folder) });
  const board = path.join(await owner.teamHome(), 'db.sqlite');
  await step('Ana adds a third agent.', async () => {
    const folder = owner.scratchRepo('bench-third');
    await publish(servers, 'bench-third', folder);
    const created = await owner.rpc('workspace.create', { name: 'bench-third', folder, machine: await owner.node(), account: 'ana-fake', request_id: randomUUID() }, 120_000);
    const operation = await until('the third workspace operation', 120_000, async () => {
      const value = await owner.rpc('operation.get', { operation: created.operation });
      return value.state === 'running' ? null : value;
    });
    if (operation.state !== 'done') throw new Error(operation.message || 'the third workspace did not start');
  });
  const tasks = [];
  await step('Ana assigns three tasks.', async () => {
    for (const [agent, title] of [['bench-ana', 'First waiting task'], ['bench', 'Second waiting task'], ['bench-third', 'Third waiting task']]) {
      const caller = agent === 'bench' ? mini : owner;
      const result = await caller.rpc('task.new', { owner: agent, title, body: 'Work on the task.', time_box: '1h', ...(agent === 'bench' ? { this_device: true } : {}), request_id: randomUUID() });
      tasks.push({ agent, title, id: result.task });
    }
  });
  await step('Ana picks the Mini for all three tasks.', async () => {
    if (await owner.shown('Back to app')) await owner.click('Back to app');
    for (const task of tasks) {
      await expect.task(owner, task.id).state('doing');
      if ((await owner.rpc('task.get', { task: task.id })).device === await mini.node()) continue;
      await until('Ana opens Tasks', 30_000, async () => { await owner.click('Tasks'); return true; });
      await until('Ana opens the task', 30_000, async () => { await owner.click(task.title); return true; });
      await until('the task device opens its Run on menu', 30_000, () => owner.app(`(() => {
        const label = [...document.querySelectorAll('dt')].find(element => element.textContent.trim() === 'Runs on');
        const button = label?.nextElementSibling?.querySelector('button');
        if (!button || button.disabled) return false;
        button.click(); return true;
      })()`));
      await until('Mini is offered in the Run on menu', 30_000, () => owner.app(`(() => {
        const label = [...document.querySelectorAll('[role="menuitem"] span')].find(element => element.textContent.trim() === 'Mini');
        const item = label?.closest('[role="menuitem"]');
        if (!item || item.getAttribute('aria-disabled') === 'true') return false;
        item.click(); return true;
      })()`));
      await expect.task(owner, task.id).runsOn('Mini');
    }
  });
  await step('All three agents work on the Mini.', async () => {
    const began = Date.now();
    await Promise.all(tasks.map((task) => startedOnMini(owner, mini, task, board, 0, began, 150_000)));
  });
  await step('Ana logs out and all three agents show the same login wait.', async () => {
    await logoutOnMini(owner, mini);
    for (const task of tasks) {
      const agent = (await owner.rpc('task.get', { task: task.id })).acting;
      await closeForLogin(owner, agent);
    }
    for (const task of tasks) {
      const agent = (await owner.rpc('task.get', { task: task.id })).acting;
      await owner.rpc('chat.send', { agent, body: `loginwait${task.id}`, request_id: randomUUID() });
    }
    for (const task of tasks) {
      await owner.openTaskAgent(task.id);
      await expect.shown(owner, 'Not logged in on Mini');
    }
  });
  await step('One login starts all three tasks within 30 seconds.', async () => {
    const mark = eventMark(board);
    const began = Date.now();
    await owner.click('Log in');
    await until('the login code field appears', 30_000, () => owner.app(`(() => {
      const input = document.querySelector('input[aria-label="Code"]');
      if (!input) return false;
      Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set.call(input, 'bench-code');
      input.dispatchEvent(new Event('input', { bubbles: true }));
      return true;
    })()`));
    await owner.click('Connect');
    await Promise.all(tasks.map((task) => startedOnMini(owner, mini, task, board, mark, began, 30_000, false, `loginwait${task.id}`)));
  });
  const lift = await mini.fault.wall('ana-fake', { resetInMinutes: 30 });
  let wallMark;
  try {
    await step('The usage wall is shown as a wait.', async () => {
      for (const task of tasks) {
        const agent = (await owner.rpc('task.get', { task: task.id })).acting;
        await owner.rpc('chat.send', { agent, body: `wallwait${task.id}`, request_id: randomUUID() });
      }
      for (const task of tasks) {
        await owner.openTaskAgent(task.id);
        await expect.shown(owner, 'limit');
      }
    });
  } finally { wallMark = eventMark(board); await lift(); }
  await step('Lifting the wall releases the work.', async () => {
    const began = Date.now();
    await Promise.all(tasks.map((task) => startedOnMini(owner, mini, task, board, wallMark, began, 150_000, true, `wallwait${task.id}`)));
  });
  await step('All three agents wait again for the Mini login.', async () => {
    await logoutOnMini(owner, mini);
    for (const task of tasks) {
      const agent = (await owner.rpc('task.get', { task: task.id })).acting;
      await closeForLogin(owner, agent);
    }
    for (const task of tasks) {
      const agent = (await owner.rpc('task.get', { task: task.id })).acting;
      await owner.rpc('chat.send', { agent, body: `offlinewait${task.id}`, request_id: randomUUID() });
    }
    for (const task of tasks) {
      await owner.openTaskAgent(task.id);
      await expect.shown(owner, 'Not logged in on Mini');
    }
  });
  let offlineMark, restarted;
  await step('The account logs in while the Mini service is stopped.', async () => {
    const restart = await mini.fault.stopDaemon();
    try { await mini.fault.offlineLogin('ana-fake'); } finally { offlineMark = eventMark(board); restarted = Date.now(); await restart(); }
  });
  await step('The restarted service releases all three tasks within 30 seconds.', async () => {
    await Promise.all(tasks.map((task) => startedOnMini(owner, mini, task, board, offlineMark, restarted, 30_000, false, `offlinewait${task.id}`)));
  });
}

