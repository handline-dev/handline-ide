// Two people follow the invite path in their own apps and browsers.
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { setTimeout as sleep } from 'node:timers/promises';
import { connect } from '../app-bench.mjs';

const state = (root, name) => JSON.parse(fs.readFileSync(path.join(
  process.env.HANDLINE_HOME ?? path.join(os.homedir(), '.handline'),
  'app-instances', `${path.basename(root)}--${name}.json`,
), 'utf8'));

async function evaluate(port, expression, select) {
  const pages = await (await fetch(`http://127.0.0.1:${port}/json`)).json();
  const page = pages.find(select);
  if (!page) throw new Error('window is not ready');
  const connection = await connect(page.webSocketDebuggerUrl);
  try {
    const result = await connection.call('Runtime.evaluate', { expression, returnByValue: true, awaitPromise: true });
    if (result.exceptionDetails) throw new Error('window action failed');
    return result.result.value;
  } finally { connection.close(); }
}

async function waitFor(what, read, accept = Boolean) {
  let last;
  for (let tries = 0; tries < 120; tries++) {
    try { last = await read(); if (accept(last)) return last; } catch { /* window may be navigating */ }
    await sleep(500);
  }
  throw new Error(`timed out waiting for ${what}`);
}

export async function inviteJoin({ api, runId, step, root, site }) {
  const app = async (name, expression) => {
    const instance = state(root, name);
    return evaluate(instance.debugPort, expression, (page) => page.type === 'page' && page.url.startsWith(`http://127.0.0.1:${instance.webPort}/`));
  };
  const browser = async (name, expression) => {
    const instance = state(root, name);
    return evaluate(instance.bench.browserPort, expression, (page) => page.type === 'page' && /^https?:/.test(page.url));
  };
  const people = async (name) => {
    const instance = state(root, name);
    return app(name, `(async () => {
      const socket = new WebSocket('ws://127.0.0.1:${instance.listenPort}/rpc');
      const call = (id, method, params) => new Promise((resolve, reject) => {
        const timer = setTimeout(() => reject(new Error('RPC timeout')), 5000);
        const receive = (event) => {
          const reply = JSON.parse(event.data);
          if (reply.id !== id) return;
          socket.removeEventListener('message', receive); clearTimeout(timer);
          reply.error ? reject(new Error('RPC refused')) : resolve(reply.result);
        };
        socket.addEventListener('message', receive);
        socket.send(JSON.stringify({ jsonrpc: '2.0', id, method, params }));
      });
      await new Promise((resolve, reject) => { socket.onopen = resolve; socket.onerror = reject; });
      try {
        await call(1, 'hello', { client: 'web-pc', protocol: 1, token: window.handline.token() });
        const result = await call(2, 'people.list', {});
        return result.people.map(p => ({ name: p.display_name, state: p.join_state, removed: p.removed }));
      } finally { socket.close(); }
    })()`);
  };
  const text = (name) => app(name, 'document.body.innerText');
  const browserText = (name) => browser(name, 'document.body.innerText');
  const click = async (read, label) => {
    await waitFor(label, () => read(`(() => { const b = [...document.querySelectorAll('button, a, input[type=submit]')].find(e => (e.innerText || e.value || '').trim().includes(${JSON.stringify(label)})); return !!b && !b.disabled; })()`));
    await sleep(1500);
    await read(`(() => { const b = [...document.querySelectorAll('button, a, input[type=submit]')].find(e => (e.innerText || e.value || '').trim().includes(${JSON.stringify(label)})); if (!b || b.disabled) throw new Error('action disappeared'); b.click(); })()`);
  };
  const shown = (name, label) => waitFor(`${name}: ${label}`, () => text(name), (value) => value.includes(label));
  const browserShown = (name, label) => waitFor(`${name} browser: ${label}`, () => browserText(name), (value) => value.includes(label));
  const appClick = (name, label) => click((expression) => app(name, expression), label);
  const browserClick = (name, label) => click((expression) => browser(name, expression), label);
  await step('Ana starts her own team in Handline.', async () => {
    await shown('Ana', 'Start on my own');
    await appClick('Ana', 'Start on my own');
    await appClick('Ana', 'Continue');
    await appClick('Ana', 'Not now');
    await waitFor('settings', () => app('Ana', `(() => { const b = document.querySelector('button[aria-label="Settings"]'); if (!b) return false; b.click(); return true; })()`));
    await appClick('Ana', 'People');
    await shown('Ana', 'Add person');
  });
  await step('Ana signs in and creates an invitation.', async () => {
    await api('POST', `/bench/runs/${runId}/next`, { name: 'ana' });
    await appClick('Ana', 'Add person');
    await appClick('Ana', 'Continue with Google');
    await browserShown('Ana', 'Mock');
    await browserClick('Ana', 'Mock');
    await browserShown('Ana', 'Sign in on this device?');
    await browserClick('Ana', 'Sign in');
    const next = await waitFor('Ana name or role', () => app('Ana', `(() => { const labels = [...document.querySelectorAll('button')].map(e => e.innerText.trim()); return labels.includes('Next') ? 'name' : labels.includes('Create link') ? 'role' : ''; })()`));
    if (next === 'name') {
      await app('Ana', `(() => { const input = document.querySelector('input'); Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set.call(input, 'Ana'); input.dispatchEvent(new Event('input', { bubbles: true })); })()`);
      await appClick('Ana', 'Next');
    }
    await appClick('Ana', 'Create link');
  });
  const invite = await waitFor('invite link', () => app('Ana', `([...document.querySelectorAll('input')].find(e => e.value.includes('/join/')) || {}).value`));
  const team = new URLSearchParams(new URL(invite).hash.slice(1)).get('cluster');
  if (!team) throw new Error('the invite has no team name');
  await step('Ben opens the invitation and signs in once.', async () => {
    await api('POST', `/bench/runs/${runId}/next`, { name: 'ben' });
    if (!site) throw new Error('the local invite site was not supplied');
    const target = new URL(invite);
    const local = new URL(target.pathname + target.search + target.hash, site);
    const instance = state(root, 'Ben');
    const pages = await (await fetch(`http://127.0.0.1:${instance.bench.browserPort}/json`)).json();
    const page = pages.find((p) => p.type === 'page');
    const connection = await connect(page.webSocketDebuggerUrl);
    try { await connection.call('Page.navigate', { url: local.toString() }); } finally { connection.close(); }
    await browserShown('Ben', 'Mock');
    await browserClick('Ben', 'Mock');
    await browserShown('Ben', 'Open Handline');
    await browserClick('Ben', 'Open Handline');
  });
  await step('Ben confirms the team in Handline.', async () => {
    await waitFor(`Ben's Join ${team} confirmation`, () => app('Ben', `!![...document.querySelectorAll('button')].find(e => e.innerText.trim() === ${JSON.stringify(`Join ${team}`)} && !e.disabled)`));
    await sleep(2000);
    await appClick('Ben', `Join ${team}`);
    await shown('Ben', `How do you want to see ${team}?`);
    await appClick('Ben', 'Continue');
    await appClick('Ben', 'Not now');
    await appClick('Ana', 'Done');
    await waitFor('Ben’s joined team', () => text('Ben'), (value) => value.includes(team) && /\bteam\b/i.test(value) && !value.includes('Sign in to open') && !value.includes(`Join ${team}?`));
    await shown('Ana', 'ben');
    await waitFor('Ben in Ana’s people list', () => people('Ana'), (rows) => rows.some((row) => /ben/i.test(row.name || '') && row.state === 'joined' && !row.removed));
  });
}
