import { test } from 'node:test';
import assert from 'node:assert/strict';
import http from 'node:http';
import { WebSocketServer } from 'ws';
import { drive, stepCalls } from '#src/webtabs.ts';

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
