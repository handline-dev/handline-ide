import fs from 'node:fs';
import { randomUUID } from 'node:crypto';
import { execFileSync } from 'node:child_process';
import path from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { connect } from '../app-bench.mjs';
import { until } from './wait.mjs';
import { Missing } from './results.mjs';
import { faults } from './faults.mjs';

// Give the isolated clone a complete one-commit history, so its work can be bundled into an empty mirror.
export function completeScratchRepo(repo, source, env) {
  for (const key of ['user.name', 'user.email']) {
    let value;
    try { value = execFileSync('git', ['-C', source, 'config', '--get', key], { encoding: 'utf8' }).trim(); }
    catch (error) {
      if (key !== 'user.name') throw error;
      value = execFileSync('gh', ['api', 'user', '--jq', '.login'], { encoding: 'utf8' }).trim();
    }
    execFileSync('git', ['-C', repo, 'config', '--local', key, value], { env, stdio: 'ignore' });
  }
  const commit = execFileSync('git', ['-C', repo, 'commit-tree', 'HEAD^{tree}', '-m', 'scratch workspace'], { env, encoding: 'utf8' }).trim();
  execFileSync('git', ['-C', repo, 'reset', '--hard', commit], { env, stdio: 'ignore' });
  fs.unlinkSync(path.join(repo, '.git', 'shallow'));
}

async function evaluate(port, expression, select) {
  const pages = await (await fetch(`http://127.0.0.1:${port}/json`)).json();
  const page = pages.find(select);
  if (!page) throw new Error('window is not ready');
  const connection = await connect(page.webSocketDebuggerUrl, 150_000);
  try {
    const result = await connection.call('Runtime.evaluate', { expression, returnByValue: true, awaitPromise: true });
    if (result.exceptionDetails) {
      const message = result.exceptionDetails.exception?.description ?? result.exceptionDetails.text;
      if (message.includes('BENCH_METHOD_NOT_FOUND:')) throw new Missing(message);
      const evidence = message.match(/BENCH_DOORS=([^\s]+)/)?.[1];
      const error = new Error(evidence ? message.replace(/; BENCH_DOORS=[^\s]+/, '') : message);
      if (evidence) error.benchDoors = JSON.parse(decodeURIComponent(evidence));
      throw error;
    }
    return result.result.value;
  } finally { connection.close(); }
}

export function devices(definitions, stateFile, invoke, bin, base, board) {
  const names = new Set(definitions.map((device) => device.name));
  const cache = new Map();
  return (name) => {
    if (!names.has(name)) throw new Error(`unknown device ${name}`);
    if (cache.has(name)) return cache.get(name);
    const slot = definitions.findIndex((device) => device.name === name);
    const definition = definitions[slot];
    const state = () => JSON.parse(fs.readFileSync(stateFile(name), 'utf8'));
    const app = (expression) => {
      const current = state();
      return evaluate(current.debugPort, expression, (page) => page.type === 'page' && page.url.startsWith(`http://127.0.0.1:${current.webPort}/`));
    };
    const browser = (expression) => evaluate(state().bench.browserPort, expression, (page) => page.type === 'page' && /^https?:/.test(page.url));
    const session = (body, timeout = 5000) => app(`(async () => {
      const clusters = await window.handline.clusters();
      const joined = clusters.ok ? clusters.clusters.find(cluster => cluster.id) : null;
      const own = clusters.ok ? clusters.clusters.find(cluster => !cluster.id) : null;
      const urls = [...new Set(joined ? [joined.daemon, joined.relay] : [own?.daemon, own?.relay, 'ws://127.0.0.1:${state().listenPort}/rpc'])].filter(Boolean);
      let socket;
      const failures = [];
      for (const url of urls) {
        const candidate = new WebSocket(url);
        try {
          await new Promise((resolve, reject) => {
            const timer = setTimeout(() => reject(new Error('RPC connection timed out')), 5000);
            candidate.onopen = () => { clearTimeout(timer); resolve(); };
            candidate.onerror = () => { clearTimeout(timer); reject(new Error('RPC connection failed')); };
          });
          socket = candidate; break;
        } catch (error) { failures.push({ url, error: error.message }); candidate.close(); }
      }
      if (!socket) {
        const selected = joined || own;
        const state = selected ? { kind: joined ? 'joined' : 'own', reachable: selected.reachable, master: selected.master,
          engineFailed: !!selected.engineFailed, relayListed: !!selected.relay } : { kind: 'unlisted' };
        const detail = failures.map(failure => failure.url + ': ' + failure.error);
        if (joined && !joined.relay) detail.push('no relay door listed');
        const evidence = { direct: selected?.daemon, relay: selected?.relay, failures, state };
        throw new Error('the app has no reachable team door: ' + detail.join('; ') + '; cluster state ' + JSON.stringify(state) +
          '; BENCH_DOORS=' + encodeURIComponent(JSON.stringify(evidence)));
      }
      let next = 0;
      const call = (method, params) => new Promise((resolve, reject) => {
        const id = ++next;
        const timer = setTimeout(() => reject(new Error('RPC timeout')), ${Number(timeout)});
        const receive = (event) => {
          const reply = JSON.parse(event.data);
          if (reply.id !== id) return;
          socket.removeEventListener('message', receive); clearTimeout(timer);
          if (reply.error) {
            const error = new Error((reply.error.code === -32601 ? 'BENCH_METHOD_NOT_FOUND: ' : '') + [reply.error.data?.gate, reply.error.message].filter(Boolean).join(': '));
            error.gate = reply.error.data?.gate;
            reject(error);
          } else resolve(reply.result);
        };
        socket.addEventListener('message', receive);
        socket.send(JSON.stringify({ jsonrpc: '2.0', id, method, params }));
      });
      try {
        const token = joined?.token || window.handline.token();
        try { await call('hello', { client: 'web-pc', protocol: 1, token }); } catch (error) {
          if (error.gate !== 'unpaired' || !token) throw error;
          const again = await window.handline.pairAgain(token);
          if (!again?.ok || !again.token) throw error;
          await call('hello', { client: 'web-pc', protocol: 1, token: again.token });
        }
        ${body}
      } finally { socket.close(); }
    })()`);
    const rpc = (method, params = {}, timeout = 5000) => session(`return await call(${JSON.stringify(method)}, ${JSON.stringify(params)});`, timeout);
    const terminal = (agent) => session(`
      const snapshot = await call('terminal.attach', { agent: ${JSON.stringify(agent)}, format: 'text', history: 200 });
      await call('terminal.detach', { terminal: snapshot.terminal, format: 'text' });
      return { terminal: snapshot.terminal, text: [...snapshot.history.lines, ...snapshot.lines].map(row => row.text).join('\\n') };
    `);
    const typeTerminal = async (agent, line) => {
      const snapshot = await terminal(agent);
      await rpc('input.take', { agent, request_id: randomUUID() });
      try {
        await rpc('terminal.input', { terminal: snapshot.terminal, data: Buffer.from(`${line}\n`).toString('base64'), request_id: randomUUID() });
      } finally { await rpc('input.release', { agent, request_id: randomUUID() }); }
    };
    const text = () => app('document.body.innerText');
    const daemonLog = () => fs.readFileSync(path.join(state().root, 'data', 'daemon.log'), 'utf8');
    const click = async (label) => {
      const result = await app(`(() => {
      const actions = [...document.querySelectorAll('button, a, input[type=submit], [role=button]')];
      const text = element => (element.getAttribute('aria-label') || element.innerText || element.value || '').trim();
      const action = actions.find(element => text(element) === ${JSON.stringify(label)}) || actions.find(element => text(element).includes(${JSON.stringify(label)}));
      if (!action) return 'missing';
      if (action.disabled) return 'disabled';
      action.click(); return 'clicked';
    })()`);
      if (result === 'missing') throw new Missing(`action unavailable: ${label}`);
      if (result === 'disabled') throw new Error(`action disabled: ${label}`);
    };
    const openTaskAgent = async (id) => {
      const agent = (await rpc('task.get', { task: Number(id) })).acting;
      if (!agent) throw new Error('the task has no acting agent');
      await until('the task’s agent in the sidebar', 30_000, () => app(`(() => {
        const row = [...document.querySelectorAll('[data-agent]')].find(element => element.dataset.agent === ${JSON.stringify(agent)});
        const action = row?.querySelector('[role=button]');
        if (!action) return false;
        action.click(); return true;
      })()`));
    };
    const teamHome = async () => {
      const result = await app('window.handline.clusters()');
      const joined = result.ok ? result.clusters.find((cluster) => cluster.id) : null;
      return joined ? path.join(`${state().home}-clusters`, joined.id) : state().home;
    };
    const node = async () => fs.readFileSync(path.join(await teamHome(), 'node_id'), 'utf8').trim();
    const scratchRepo = (name) => {
      const current = state();
      if (!/^[a-z][a-z0-9-]*$/.test(name)) throw new Error('invalid scratch workspace name');
      const userHome = fs.realpathSync(current.env.HANDLINE_TEST_ROOT);
      const root = fs.realpathSync(current.root);
      if (path.dirname(userHome) !== root) throw new Error('device has no isolated test home');
      const repo = path.join(userHome, name);
      const source = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../..');
      const env = { HOME: userHome, PATH: process.env.PATH, GIT_CONFIG_NOSYSTEM: '1', GIT_CONFIG_GLOBAL: '/dev/null' };
      execFileSync('git', ['clone', '--quiet', '--depth', '1', '--single-branch', '--no-tags', '--branch', 'main', pathToFileURL(source).href, repo], { env, stdio: 'ignore' });
      execFileSync('git', ['-C', repo, 'remote', 'remove', 'origin'], { env, stdio: 'ignore' });
      completeScratchRepo(repo, source, env);
      return repo;
    };
    const local = async (...args) => {
      const current = state();
      const env = { PATH: process.env.PATH, HOME: current.env.HANDLINE_TEST_ROOT, HANDLINE_TEST_ROOT: current.env.HANDLINE_TEST_ROOT,
        HANDLINE_HOME: await teamHome(), HANDLINE_ACCOUNTS_HOME: current.home, HANDLINE_AGENT: '', TMPDIR: current.env.TMPDIR };
      return execFileSync(path.join(bin, 'hl'), args, { env, encoding: 'utf8' }).trim();
    };
    const people = { remove: async (personName) => {
      const matches = (await rpc('people.list')).people.filter((person) => person.display_name === personName && !person.removed);
      if (matches.length !== 1) throw new Error(`cannot identify person ${personName}`);
      await rpc('person.remove', { person: matches[0].key, request_id: randomUUID() });
    } };
    const leave = async (id = '') => {
      const result = await app(`window.handline.leaveCluster(${JSON.stringify(id)})`);
      if (!result.ok) throw new Error(result.message);
    };
    const fault = faults({ name, state, invoke, bin, base, slot, slots: definitions.length, addresses: definition.network === 'lan' ? ['::1'] : [], app, rpc, node, local, teamHome, board });
    fault.removedBy = async (owner = board()) => {
      const nodeID = await node();
      const matches = (await owner.rpc('node.status')).nodes.filter((row) => row.id === nodeID);
      if (matches.length !== 1 || !matches[0].device) throw new Error(`cannot identify ${name} on ${owner.name}`);
      await owner.rpc('device.revoke', { device: matches[0].device, request_id: randomUUID() });
    };
    const testRoot = () => fs.realpathSync(state().env.HANDLINE_TEST_ROOT);
    const value = { name, app, browser, rpc, terminal, typeTerminal, text, daemonLog, click, openTaskAgent, node, teamHome, testRoot, local, scratchRepo, people, leave, shown: async (label) => (await text()).includes(label), fault };
    cache.set(name, value);
    return value;
  };
}
