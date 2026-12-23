// Probe of the computer-use helper (tools/build-computer-use.sh): starts it as the daemon would, connects over its socket with its token, reads
// the grant status, then reads the accessibility tree of a TextEdit window and clicks one element in the background, and says whether the real
// pointer moved. node tools/computer-use-probe.mjs "<path to Handline Computer Use.app>"
// The helper takes its peer to be the daemon's program file; a run of this script names node as that peer (a dev override the release build ignores
// because it also requires the peer to carry the helper's team signature).
import { execFileSync, spawn } from 'node:child_process';
import crypto from 'node:crypto';
import fs from 'node:fs';
import net from 'node:net';
import os from 'node:os';
import path from 'node:path';

const app = process.argv[2];
if (!app) {
  console.error('usage: node tools/computer-use-probe.mjs "<Handline Computer Use.app>"');
  process.exit(2);
}
const exe = path.join(app, 'Contents', 'MacOS', 'handline-computer-use');
const dir = fs.mkdtempSync(path.join('/tmp', 'cu-'));
const socket = path.join(dir, 's');
const tokenFile = path.join(dir, 't');
const token = crypto.randomBytes(24).toString('hex');
fs.writeFileSync(tokenFile, token, { mode: 0o600 });

const status = JSON.parse(execFileSync(exe, ['--permission-status'], { encoding: 'utf8' }));
console.log('grants:', JSON.stringify(status));

const helper = spawn(exe, ['--agent', socket, '--token-file', tokenFile], {
  env: { ...process.env, HANDLINE_COMPUTER_USE_PEER: process.execPath },
  stdio: 'ignore',
});
const pointer = () =>
  execFileSync('osascript', ['-l', 'JavaScript', '-e', 'ObjC.import("AppKit"); const p=$.NSEvent.mouseLocation; Math.round(p.x)+","+Math.round(p.y)'], { encoding: 'utf8' }).trim();

let n = 0;
async function connect() {
  for (let i = 0; i < 50; i++) {
    if (fs.existsSync(socket)) break;
    await new Promise((r) => setTimeout(r, 100));
  }
  const conn = net.connect(socket);
  await new Promise((r, j) => (conn.once('connect', r), conn.once('error', j)));
  let buffer = '';
  const waiting = new Map();
  conn.on('data', (d) => {
    buffer += d;
    for (let at; (at = buffer.indexOf('\n')) >= 0; ) {
      const line = JSON.parse(buffer.slice(0, at));
      buffer = buffer.slice(at + 1);
      waiting.get(line.id)?.(line);
    }
  });
  return (method, params = {}) =>
    new Promise((resolve) => {
      const id = ++n;
      waiting.set(id, resolve);
      conn.write(`${JSON.stringify({ id, token, method, params })}\n`);
    });
}

try {
  const call = await connect();
  console.log('handshake:', JSON.stringify((await call('handshake')).result).slice(0, 200));
  execFileSync('open', ['-a', 'TextEdit']);
  await new Promise((r) => setTimeout(r, 2000));
  const state = await call('getAppState', { app: 'com.apple.TextEdit' });
  if (!state.ok) {
    console.log('getAppState refused:', JSON.stringify(state.error));
  } else {
    const text = JSON.stringify(state.result);
    console.log('tree read:', text.length, 'bytes; screenshot:', /screenshot/i.test(text));
    const rendered = state.result.tree ?? state.result.text ?? '';
    const target = /^\s*(\d+)\s+.*(text (area|entry)|AXTextArea)/im.exec(String(rendered));
    if (target) {
      const before = pointer();
      const clicked = await call('click', { app: 'com.apple.TextEdit', element_index: Number(target[1]) });
      console.log('click:', clicked.ok ? 'ok' : JSON.stringify(clicked.error), '| pointer before', before, 'after', pointer());
    } else {
      console.log('no text area element found in the tree');
    }
  }
} finally {
  helper.kill();
  fs.rmSync(dir, { recursive: true, force: true });
}
