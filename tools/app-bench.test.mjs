import assert from 'node:assert/strict';
import { spawn, spawnSync } from 'node:child_process';
import fs from 'node:fs';
import http from 'node:http';
import { createRequire } from 'node:module';
import path from 'node:path';
import { test } from 'node:test';
const { WebSocketServer } = createRequire(new URL('../apps/electron/package.json', import.meta.url))('ws');

test('stopping a named instance with keep-home preserves its files and state', () => {
  const dir = fs.mkdtempSync(path.resolve('.bench/kept-test-'));
  try {
    const root = path.join(dir, 'root');
    const home = path.join(root, 'home');
    const stateDir = path.join(dir, 'app-instances');
    fs.mkdirSync(home, { recursive: true });
    fs.mkdirSync(stateDir);
    fs.writeFileSync(path.join(home, 'marker'), 'kept');
    const file = path.join(stateDir, `${path.basename(process.cwd())}--Mini.json`);
    fs.writeFileSync(file, JSON.stringify({ root, home, debugPort: 0, pids: [] }));
    const result = spawnSync(process.execPath, ['tools/app.mjs', 'stop', '--name', 'Mini', '--keep-home'], { env: { ...process.env, HANDLINE_HOME: dir }, encoding: 'utf8' });
    assert.equal(result.status, 0, result.stderr);
    assert.equal(fs.readFileSync(path.join(home, 'marker'), 'utf8'), 'kept');
    assert.equal(JSON.parse(fs.readFileSync(file, 'utf8')).kept, true);
  } finally { fs.rmSync(dir, { recursive: true, force: true }); }
});

for (const [delay, fails] of [[5500, false], [12000, true]]) test(`a ${delay}ms capture stall writes the video`, async () => {
  const dir = fs.mkdtempSync(path.resolve('.bench/recorder-test-'));
  const recording = path.join(dir, 'recording');
  fs.mkdirSync(recording);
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
  const state = { name: 'Ana', home: dir, debugPort: port, webPort: port, bench: { browserPort: browser.address().port } };
  const script = `import { recordRun } from './tools/app-bench.mjs'; await recordRun(${JSON.stringify(recording)}, ${JSON.stringify([state])});`;
  const child = spawn(process.execPath, ['--input-type=module', '-e', script], { stdio: 'ignore' });
  try {
    await new Promise((resolve) => setTimeout(resolve, delay));
    const stateDir = path.join(dir, 'app-instances');
    fs.mkdirSync(stateDir);
    fs.writeFileSync(path.join(stateDir, `${path.basename(process.cwd())}.record.json`), JSON.stringify({ dir: recording, pid: child.pid }));
    const ffmpeg = path.join(dir, 'ffmpeg');
    fs.writeFileSync(ffmpeg, '#!/bin/sh\nfor last do :; done\ntouch "$last"\n', { mode: 0o755 });
    const video = path.join(dir, 'video.mp4');
    const stop = spawn(process.execPath, ['tools/app.mjs', 'record', 'stop', '--out', video], { env: { ...process.env, HANDLINE_HOME: dir, HANDLINE_FFMPEG: ffmpeg } });
    let error = '';
    let output = '';
    stop.stderr.on('data', (chunk) => { error += chunk; });
    stop.stdout.on('data', (chunk) => { output += chunk; });
    const code = await new Promise((resolve) => stop.once('exit', resolve));
    assert.equal(code === 0, !fails, error);
    assert.match(output, /capture gap: Ana browser at [\d.]+s for [\d.]+s/);
    assert.ok(fs.existsSync(video));
    if (fails) assert.match(error, /capture gap over 10 seconds/);
  } finally {
    child.kill('SIGKILL');
    for (const socket of sockets.clients) socket.terminate();
    sockets.close();
    server.close();
    browser.close();
    fs.rmSync(dir, { recursive: true, force: true });
  }
});
