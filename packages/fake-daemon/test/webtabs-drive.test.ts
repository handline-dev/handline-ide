import { test } from 'node:test';
import assert from 'node:assert/strict';
import http from 'node:http';
import { WebSocketServer } from 'ws';
import type { Conn } from '#src/conn.ts';
import { drive, FakeWebTabs, stepCalls } from '#src/webtabs.ts';

test("the demo agent's type and click steps go to the page's endpoint as DevTools calls, in turn", async (t) => {
  const got: string[] = [];
  const server = http.createServer((_req, res) => {
    const port = (server.address() as { port: number }).port;
    res.end(JSON.stringify([{ webSocketDebuggerUrl: `ws://127.0.0.1:${port}/devtools/page/p` }]));
  });
  const wss = new WebSocketServer({ server });
  wss.on('connection', (ws) =>
    ws.on('message', (d) => {
      const m = JSON.parse(d.toString()) as { id: number; method: string; params: { type?: string } };
      got.push(m.params.type ? `${m.method} ${m.params.type}` : m.method);
      ws.send(JSON.stringify({ id: m.id, result: {} }));
    }),
  );
  await new Promise<void>((r) => server.listen(0, '127.0.0.1', r));
  t.after(() => {
    wss.close();
    server.close();
  });
  const endpoint = `http://127.0.0.1:${(server.address() as { port: number }).port}/tok`;
  await drive(endpoint, stepCalls('type'));
  await drive(endpoint, stepCalls('click'));
  await drive(endpoint, stepCalls('hover'));
  assert.deepEqual(got, [
    'Runtime.evaluate',
    'Input.insertText',
    'Input.dispatchMouseEvent mousePressed',
    'Input.dispatchMouseEvent mouseReleased',
  ]);
});

test('the demo agent asks a window for its tab once, however often the app serves', () => {
  const asked: string[] = [];
  const tabs = new FakeWebTabs((_c, method) => void asked.push(method));
  tabs.demo = 'gp.ann';
  const app = {} as Conn;
  tabs.call('webtab.serve', {}, app);
  tabs.call('webtab.serve', { used: 1 }, app);
  assert.deepEqual(asked, ['webtab_open']);
  tabs.call('webtab.serve', { stop: true }, app);
  tabs.call('webtab.serve', {}, app);
  assert.deepEqual(asked, ['webtab_open', 'webtab_open'], 'a window opened anew');
});

test('an app back after a drop is told who drives its tab, and is not asked for another', () => {
  const told: [string, unknown][] = [];
  const tabs = new FakeWebTabs((_c, method, params) => void told.push([method, params]));
  tabs.demo = 'gp.ann';
  tabs.call('webtab.serve', {}, {} as Conn);
  tabs.call('webtab.set', { tab: 'w1', open: 'demo' }, {} as Conn);
  told.length = 0;
  const back = {} as Conn;
  tabs.call('webtab.serve', {}, back);
  tabs.call('webtab.set', { tab: 'w1', user: 'gp.ann' }, back);
  assert.deepEqual(told, [['webtab_user', { tab: 'w1', agent: 'gp.ann' }]]);
});
