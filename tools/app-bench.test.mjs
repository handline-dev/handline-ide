import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import fs from 'node:fs';
import http from 'node:http';
import { createRequire } from 'node:module';
import path from 'node:path';
import { test } from 'node:test';
const { WebSocketServer } = createRequire(new URL('../apps/electron/package.json', import.meta.url))('ws');

test('a stalled window is recorded as a gap without stopping other windows', async () => {
  const dir = fs.mkdtempSync(path.resolve('.bench/recorder-test-'));
  const server = http.createServer();
  const sockets = new WebSocketServer({ server });
  await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve));
  const port = server.address().port;
  const page = (id, title, url) => ({ id, title, url, type: 'page', webSocketDebuggerUrl: `ws://127.0.0.1:${port}/${id}` });
  const pages = [page('appstrip', 'bench-strip Handline', 'http://strip'), page('browserstrip', 'bench-strip browser', 'http://strip'), page('app', 'app', `http://127.0.0.1:${port}/app`)];
  server.on('request', (req, res) => { res.end(JSON.stringify(req.url === '/browser/json' ? [page('browser', 'browser', 'http://browser')] : pages)); });
  // Use a separate HTTP server for the browser target, as the recorder does.
  const browser = http.createServer((req, res) => res.end(JSON.stringify([page('browser', 'browser', 'http://browser')])));
  await new Promise((resolve) => browser.listen(0, '127.0.0.1', resolve));
  sockets.on('connection', (socket, req) => socket.on('message', (message) => {
    const call = JSON.parse(message);
    if (req.url !== '/browser') socket.send(JSON.stringify({ id: call.id, result: { data: Buffer.from('picture').toString('base64') } }));
  }));
  const state = { name: 'Ana', debugPort: port, webPort: port, bench: { browserPort: browser.address().port } };
  const script = `import { recordRun } from './tools/app-bench.mjs'; await recordRun(${JSON.stringify(dir)}, ${JSON.stringify([state])});`;
  const beforeStart = Date.now();
  const child = spawn(process.execPath, ['--input-type=module', '-e', script], { stdio: 'ignore' });
  try {
    await new Promise((resolve) => setTimeout(resolve, 5500));
    const stateDir = path.join(dir, 'app-instances');
    fs.mkdirSync(stateDir);
    fs.writeFileSync(path.join(stateDir, `${path.basename(process.cwd())}.record.json`), JSON.stringify({ dir, pid: child.pid }));
    const stop = spawn(process.execPath, ['tools/app.mjs', 'record', 'stop', '--out', path.join(dir, 'video.mp4')], { env: { ...process.env, HANDLINE_HOME: dir } });
    let error = '';
    stop.stderr.on('data', (chunk) => { error += chunk; });
    const code = await new Promise((resolve) => stop.once('exit', resolve));
    assert.notEqual(code, 0);
    assert.match(error, /Ana browser .*frames and record\.log kept/);
    const meta = JSON.parse(fs.readFileSync(path.join(dir, 'meta.json'), 'utf8'));
    assert.ok(meta.started >= beforeStart && meta.started <= Date.now());
    assert.ok(meta.gaps.find((gap) => gap.window === 'browser').seconds > 3);
    assert.ok(meta.gaps.find((gap) => gap.window === 'app').seconds < 3);
    assert.ok(fs.readdirSync(path.join(dir, 'Ana', 'app')).length >= 20);
  } finally {
    child.kill('SIGKILL');
    for (const socket of sockets.clients) socket.terminate();
    sockets.close();
    server.close();
    browser.close();
    fs.rmSync(dir, { recursive: true, force: true });
  }
});
