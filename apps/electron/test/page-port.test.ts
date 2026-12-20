import { test } from 'node:test';
import assert from 'node:assert/strict';
import { PagePorts, servePorts, WAITING_MAX, type Port } from '#src/page-port/main.ts';
import { pagePort } from '#src/page-port/page.ts';

function page(id: number) {
  const on = new Map<string, () => void>();
  let destroyed = false;
  return {
    id,
    isDestroyed: () => destroyed,
    once: (ev: 'destroyed', f: () => void) => on.set(ev, f),
    destroy: () => {
      destroyed = true;
      on.get('destroyed')?.();
    },
  };
}

function port() {
  const got: unknown[] = [];
  let closed = false;
  let onClose = () => {};
  const p: Port & { got: unknown[]; closed: () => boolean; drop: () => void } = {
    got,
    postMessage: (m) => got.push(m),
    start: () => {},
    close: () => (closed = true),
    once: (_ev, f) => (onClose = f),
    closed: () => closed,
    drop: () => onClose(),
  };
  return p;
}

test('messages sent before the page gave its port wait for it, in order and up to a bound that drops older news first', () => {
  const ports = new PagePorts();
  const w = page(1);
  ports.send(w, 'token', 't');
  for (let i = 0; i < WAITING_MAX + 1; i++) ports.send(w, 'c', i);
  const p = port();
  ports.took(w, p);
  assert.equal(p.got.length, WAITING_MAX);
  assert.deepEqual(p.got.slice(0, 2), [
    { channel: 'token', args: ['t'] },
    { channel: 'c', args: [2] },
  ]);
  ports.send(w, 'd', 'x', 1);
  assert.deepEqual(p.got.at(-1), { channel: 'd', args: ['x', 1] });
});

test('a page loaded anew gives a new port, which takes the old one`s place; between the two, messages wait', () => {
  const ports = new PagePorts();
  const w = page(1);
  const first = port();
  ports.took(w, first);
  first.drop(); // the old document went
  ports.send(w, 'c', 1);
  const second = port();
  ports.took(w, second);
  assert.deepEqual(second.got, [{ channel: 'c', args: [1] }]);
  // A new port before the old one's close: the late close does not take the new one away.
  const third = port();
  ports.took(w, third);
  assert.equal(second.closed(), true);
  second.drop();
  ports.send(w, 'd');
  assert.deepEqual(third.got, [{ channel: 'd', args: [] }]);
});

test('a closed page gets nothing and its port is closed', () => {
  const ports = new PagePorts();
  const w = page(1);
  const p = port();
  ports.took(w, p);
  w.destroy();
  ports.send(w, 'c');
  ports.send(null, 'c');
  assert.equal(p.got.length, 0);
  assert.equal(p.closed(), true);
  const late = port();
  ports.took(w, late);
  assert.equal(late.closed(), true);
});

test('only the top frame of a page on the app`s origin gives a port, and the ports are served once', () => {
  const ports = new PagePorts();
  const listeners: ((e: unknown) => void)[] = [];
  const ipc = { on: ((_c: string, f: (e: unknown) => void) => listeners.push(f)) as never };
  servePorts(ipc, 'http://127.0.0.1:4000', ports);
  servePorts(ipc, 'http://127.0.0.1:4000', ports);
  assert.equal(listeners.length, 1);
  const top = { url: 'http://127.0.0.1:4000/', parent: null };
  const w = { ...page(1), mainFrame: top };
  const sub = port();
  listeners[0]({ ports: [sub], sender: w, senderFrame: { url: 'http://127.0.0.1:4000/x', parent: top } });
  const foreign = port();
  const other = { url: 'https://evil.test/', parent: null };
  listeners[0]({ ports: [foreign], sender: { ...page(2), mainFrame: other }, senderFrame: other });
  assert.equal(sub.closed(), true);
  assert.equal(foreign.closed(), true);
  const mine = port();
  listeners[0]({ ports: [mine], sender: w, senderFrame: top });
  ports.send(w, 'c');
  assert.equal(mine.got.length, 1);
});

test('the page end hears the shell by channel, with each message`s args', async () => {
  const posted: MessagePort[] = [];
  const port = pagePort({ postMessage: (_c, _m, transfer) => posted.push(...transfer) });
  const heard: unknown[][] = [];
  const got = new Promise<void>((r) =>
    port.on('handline:daemon', (_e, ...args) => {
      heard.push(args);
      r();
    }),
  );
  const shell = posted[0];
  shell.postMessage('noise');
  shell.postMessage({ channel: 'handline:other', args: [1] });
  shell.postMessage({ channel: 'handline:daemon', args: [{ up: true }, 2] });
  await got;
  shell.close();
  assert.deepEqual(heard, [[{ up: true }, 2]]);
});
