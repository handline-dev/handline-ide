import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import test, { after } from 'node:test';
import { VoiceModel, type Got, type Model, type ModelState } from '#src/voice/model.ts';

const root = fs.mkdtempSync(path.join(os.tmpdir(), 'hl-vm-'));
after(() => fs.rmSync(root, { recursive: true, force: true }));

const bytes = Buffer.from('a model archive, as bytes, long enough to come in a few chunks');
const model: Model = {
  url: 'https://example.com/m.tar.bz2',
  sha256: createHash('sha256').update(bytes).digest('hex'),
  bytes: bytes.length,
  folder: 'm',
  files: ['a.onnx'],
};

async function* chunks(b: Buffer, size = 16) {
  for (let i = 0; i < b.length; i += size) yield b.subarray(i, i + size);
}

/** Unpacks by writing the model's files, after checking it was handed the whole archive. */
const extract = async (archive: string, into: string) => {
  assert.deepEqual(fs.readFileSync(archive), bytes);
  fs.mkdirSync(path.join(into, 'm'));
  fs.writeFileSync(path.join(into, 'm', 'a.onnx'), 'x');
};

let n = 0;
function setup(
  get: (from: number, signal: AbortSignal) => Promise<Got>,
  more: { stallMs?: number; m?: Model; extract?: typeof extract } = {},
) {
  const dir = path.join(root, `d${++n}`);
  const states: ModelState[] = [];
  const vm = new VoiceModel({
    dir,
    get: (_u, from, s) => get(from, s),
    extract: more.extract ?? extract,
    model: more.m ?? model,
    stallMs: more.stallMs,
  });
  vm.onChange((s) => states.push(s));
  return { dir, vm, states, partial: path.join(dir, 'model.tar.bz2.partial') };
}

test('downloads, checks and unpacks the model, telling the bytes as they come; then it is ready', async () => {
  const { vm, states, dir } = setup(async () => ({ status: 200, start: null, body: chunks(bytes) }));
  await vm.download();
  assert.deepEqual(vm.state(), { state: 'ready' });
  assert.equal(vm.folder(), path.join(dir, 'm'));
  assert.deepEqual(states.at(-2), { state: 'downloading', got: bytes.length, total: bytes.length });
  assert.equal(fs.existsSync(path.join(dir, 'model.tar.bz2.partial')), false);
  assert.deepEqual(new VoiceModel({ dir, get: () => Promise.reject(new Error('no')), extract, model }).state(), { state: 'ready' });
});

test('resumes from what a stopped download left: a 206 from that byte appends, a 200 starts over', async () => {
  const asked: number[] = [];
  const part = setup(async (from) => {
    asked.push(from);
    return { status: 206, start: from, body: chunks(bytes.subarray(from)) };
  });
  fs.mkdirSync(part.dir, { recursive: true });
  fs.writeFileSync(part.partial, bytes.subarray(0, 20));
  await part.vm.download();
  assert.deepEqual(asked, [20]);
  assert.deepEqual(part.vm.state(), { state: 'ready' });

  const whole = setup(async () => ({ status: 200, start: null, body: chunks(bytes) }));
  fs.mkdirSync(whole.dir, { recursive: true });
  fs.writeFileSync(whole.partial, 'something else');
  await whole.vm.download();
  assert.deepEqual(whole.vm.state(), { state: 'ready' });
});

test('a 206 that starts elsewhere, or another status, fails and keeps what was received', async () => {
  const off = setup(async (from) => ({ status: 206, start: from + 1, body: chunks(bytes) }));
  fs.mkdirSync(off.dir, { recursive: true });
  fs.writeFileSync(off.partial, bytes.subarray(0, 10));
  await off.vm.download();
  assert.deepEqual(off.vm.state(), { state: 'failed', message: 'the download answered 206' });
  assert.equal(fs.statSync(off.partial).size, 10);

  const gone = setup(async () => ({ status: 404, start: null, body: chunks(Buffer.alloc(0)) }));
  await gone.vm.download();
  assert.deepEqual(gone.vm.state(), { state: 'failed', message: 'the download answered 404' });
});

test('an archive that does not match its checksum is deleted, so the next try starts over', async () => {
  const bad = Buffer.from(bytes);
  bad[0] ^= 1;
  const { vm, partial } = setup(async () => ({ status: 200, start: null, body: chunks(bad) }));
  await vm.download();
  assert.deepEqual(vm.state(), { state: 'failed', message: 'the download did not match its checksum' });
  assert.equal(fs.existsSync(partial), false);
});

test('a download that ends short fails; one that receives nothing for the stall time fails as stalled', async (t) => {
  const short = setup(async () => ({ status: 200, start: null, body: chunks(bytes.subarray(0, 30)) }));
  await short.vm.download();
  assert.deepEqual(short.vm.state(), { state: 'failed', message: `the download ended at 30 of ${bytes.length} bytes` });

  t.mock.timers.enable({ apis: ['setTimeout'] });
  let waiting: () => void = () => {};
  const bodyWaiting = new Promise<void>((resolve) => {
    waiting = resolve;
  });
  const stuck = setup(
    async (_from, signal) => ({
      status: 200,
      start: null,
      body: (async function* () {
        yield bytes.subarray(0, 8);
        await new Promise((_r, reject) => {
          signal.addEventListener('abort', () => reject(new Error('aborted')));
          waiting();
        });
      })(),
    }),
    { stallMs: 20 },
  );
  const download = stuck.vm.download();
  await bodyWaiting;
  while (!fs.existsSync(stuck.partial) || fs.statSync(stuck.partial).size !== 8) {
    await new Promise<void>((resolve) => setImmediate(resolve));
  }
  t.mock.timers.tick(20);
  await download;
  assert.deepEqual(stuck.vm.state(), { state: 'failed', message: 'the download stalled' });
  assert.equal(fs.statSync(stuck.partial).size, 8);
});

test('cancel stops a download, keeping its part; remove deletes the model and any part', async () => {
  let release: () => void = () => {};
  const { vm, partial, dir } = setup(
    async (_from, signal) => ({
      status: 200,
      start: null,
      body: (async function* () {
        yield bytes.subarray(0, 8);
        await new Promise<void>((resolve, reject) => {
          release = resolve;
          if (signal.aborted) reject(new Error('aborted'));
          signal.addEventListener('abort', () => reject(new Error('aborted')));
        });
      })(),
    }),
    { stallMs: 2000 },
  );
  const running = vm.download();
  while (!fs.existsSync(partial) || fs.statSync(partial).size < 8) await new Promise((r) => setTimeout(r, 1));
  vm.cancel();
  await running;
  release();
  assert.deepEqual(vm.state(), { state: 'none' });
  assert.equal(fs.statSync(partial).size, 8);
  vm.remove();
  assert.equal(fs.existsSync(dir), false);
  assert.deepEqual(vm.state(), { state: 'none' });
});

test('a download asked right after a cancel resumes once the stopped one has let go; a cancel while unpacking ends with no model', async () => {
  let calls = 0;
  const { vm, partial } = setup(async (from, signal) => {
    if (++calls > 1) return { status: 206, start: from, body: chunks(bytes.subarray(from)) };
    return {
      status: 200,
      start: null,
      body: (async function* () {
        yield bytes.subarray(0, 8);
        await new Promise<void>((_resolve, reject) => {
          if (signal.aborted) reject(new Error('aborted'));
          signal.addEventListener('abort', () => reject(new Error('aborted')));
        });
      })(),
    };
  });
  const first = vm.download();
  while (!fs.existsSync(partial) || fs.statSync(partial).size < 8) await new Promise((r) => setTimeout(r, 1));
  vm.cancel();
  await Promise.all([first, vm.download()]);
  assert.deepEqual(vm.state(), { state: 'ready' });

  const late = setup(async () => ({ status: 200, start: null, body: chunks(bytes) }), {
    extract: async (archive, into) => {
      await extract(archive, into);
      late.vm.cancel();
    },
  });
  await late.vm.download();
  assert.deepEqual(late.vm.state(), { state: 'none' });
  assert.equal(fs.existsSync(path.join(late.dir, 'm')), false);
});
