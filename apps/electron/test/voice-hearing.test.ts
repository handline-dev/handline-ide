import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import test, { after } from 'node:test';
import type { ShellVoiceEvent } from '@handline/app-core/voice';
import type { Sender } from '#src/bridge.ts';
import { ShellVoiceCalls } from '#src/voice/calls.ts';
import { Hearing, pieces, RATE, readHearing, type HearAnswer, type HearAsk, type HearingState } from '#src/voice/hearing.ts';
import type { ModelState, VoiceModel } from '#src/voice/model.ts';

const root = fs.mkdtempSync(path.join(os.tmpdir(), 'hl-vh-'));
after(() => fs.rmSync(root, { recursive: true, force: true }));

let n = 0;
function make({ ready = true, available = true } = {}) {
  const dir = path.join(root, `d${++n}`);
  let state: ModelState = ready ? { state: 'ready' } : { state: 'none' };
  let modelChanged: (s: ModelState) => void = () => {};
  let downloads = 0;
  const model = {
    state: () => state,
    folder: () => (state.state === 'ready' ? '/model' : null),
    onChange: (f: (s: ModelState) => void) => void (modelChanged = f),
    download: async () => void downloads++,
    cancel: () => {},
    remove: () => void (state = { state: 'none' }),
  } as unknown as VoiceModel;
  const asked: HearAsk[] = [];
  const told: HearingState[] = [];
  let answer: (a: HearAnswer) => void = () => {};
  let exit: () => void = () => {};
  let workers = 0;
  let killed = 0;
  const hearing = new Hearing({
    model,
    available,
    prefsFile: path.join(dir, 'hearing.json'),
    startWorker: () => {
      workers++;
      return {
        ask: (a) => void asked.push(a),
        onAnswer: (f) => void (answer = f),
        onExit: (f) => void (exit = f),
        kill: () => void killed++,
      };
    },
    changed: (s) => void told.push(s),
  });
  return {
    hearing,
    dir,
    asked,
    told,
    answer: (a: HearAnswer) => answer(a),
    exit: () => exit(),
    workers: () => workers,
    killed: () => killed,
    downloads: () => downloads,
    setModel(s: ModelState) {
      state = s;
      modelChanged(s);
    },
  };
}

const tick = () => new Promise((r) => setImmediate(r));

test('a short hold is one piece; a long one is cut at its quietest tenth of a second, no piece over 15 s', () => {
  const short = new Int16Array(3 * RATE).fill(16384);
  assert.deepEqual(
    pieces(short).map((p) => p.length),
    [3 * RATE],
  );
  assert.equal(pieces(short)[0][0], 0.5);
  const long = new Int16Array(32 * RATE).fill(8000);
  long.fill(0, 9 * RATE, 9 * RATE + RATE / 10);
  long.fill(0, 21 * RATE, 21 * RATE + RATE / 5);
  const cut = pieces(long).map((p) => p.length / RATE);
  assert.deepEqual(cut, [9.05, 12.05, 10.9]);
  assert.ok(pieces(new Int16Array(40 * RATE)).every((p) => p.length <= 15 * RATE));
  assert.deepEqual(pieces(new Int16Array(0)), []);
});

test('Best is the default; the engine and a stopped download are kept per Mac; a bad file reads as the defaults', () => {
  const h = make();
  assert.deepEqual(readHearing(path.join(h.dir, 'hearing.json')), { engine: 'best', stopped: false });
  h.hearing.set('apple');
  h.hearing.cancel();
  assert.deepEqual(readHearing(path.join(h.dir, 'hearing.json')), { engine: 'apple', stopped: true });
  assert.deepEqual(h.told.at(-1), { engine: 'apple', stopped: true, available: true, model: { state: 'ready' } });
  fs.writeFileSync(path.join(h.dir, 'hearing.json'), '{"engine":"loud","stopped":"yes"}');
  assert.deepEqual(readHearing(path.join(h.dir, 'hearing.json')), { engine: 'best', stopped: false });
});

test('with no model a hold goes to Apple and the download starts by itself, unless the person stopped it', () => {
  const h = make({ ready: false });
  assert.equal(h.hearing.takesHold(), false);
  assert.equal(h.downloads(), 1);
  h.setModel({ state: 'downloading', got: 1, total: 2 });
  assert.equal(h.hearing.takesHold(), false);
  assert.equal(h.downloads(), 1, 'a download under way is not started again');
  h.hearing.cancel();
  h.setModel({ state: 'none' });
  assert.equal(h.hearing.takesHold(), false);
  assert.equal(h.downloads(), 1);
  void h.hearing.download();
  assert.equal(h.downloads(), 2);
  assert.equal(h.hearing.state().stopped, false);
  h.hearing.set('apple');
  h.setModel({ state: 'ready' });
  assert.equal(h.hearing.takesHold(), false, 'Apple picked');
  assert.equal(make({ available: false }).hearing.takesHold(), false);
});

test('a hold the model takes warms the worker; its words come back in pieces order; a dead worker fails what it held', async () => {
  const h = make();
  assert.equal(h.hearing.takesHold(), true);
  assert.equal(h.workers(), 1);
  const words = h.hearing.recognise(new Int16Array(RATE));
  assert.equal(h.asked.length, 1);
  assert.equal(h.asked[0].pieces.length, 1);
  h.answer({ id: h.asked[0].id, ok: true, text: ' 이 브랜치 merge 해 주세요. ' });
  assert.equal(await words, '이 브랜치 merge 해 주세요.');
  assert.equal(await h.hearing.recognise(new Int16Array(0)), '');
  const lost = h.hearing.recognise(new Int16Array(RATE));
  h.exit();
  await assert.rejects(lost, /stopped/);
  assert.equal(h.hearing.takesHold(), true);
  assert.equal(h.workers(), 2, 'the next hold starts the worker again');
});

test('a worker that dies before its first answer sends holds to Apple until the model is downloaded again', () => {
  const h = make();
  assert.equal(h.hearing.takesHold(), true);
  h.exit();
  assert.equal(h.hearing.takesHold(), false);
  void h.hearing.download();
  assert.equal(h.hearing.takesHold(), true);
});

test('a failed download starts again by itself once', () => {
  const h = make({ ready: false });
  h.setModel({ state: 'failed', message: 'the download did not match its checksum' });
  h.hearing.takesHold();
  h.hearing.takesHold();
  assert.equal(h.downloads(), 1);
});

test('the model removed ends the worker', () => {
  const h = make();
  h.hearing.takesHold();
  h.hearing.remove();
  assert.equal(h.killed(), 1);
  assert.equal(h.hearing.takesHold(), false);
});

const ORIGIN = 'http://127.0.0.1:5000';
const top: Sender = { senderFrame: { url: `${ORIGIN}/`, parent: null } };

function shell(takes: boolean) {
  const written: unknown[] = [];
  const sent: ShellVoiceEvent[] = [];
  let line: (l: string) => void = () => undefined;
  const heard: Int16Array[] = [];
  let finish: (text: string) => void = () => {};
  const picked: string[] = [];
  const calls = new ShellVoiceCalls(ORIGIN, {
    platform: 'darwin',
    helper: '/bin/handline-voice',
    start: () => ({ write: (l) => void written.push(JSON.parse(l)), onLine: (f) => (line = f), onExit: () => {} }),
    languages: () => ['en-KR'],
    send: (e) => void sent.push(e),
    openExternal: async () => {},
    hearing: {
      state: () => ({ engine: 'best', stopped: false, available: true, model: { state: 'ready' } }),
      set: (e) => void picked.push(e),
      download: async () => {},
      cancel: () => {},
      remove: () => {},
      takesHold: () => takes,
      recognise: (s) => {
        heard.push(s);
        return new Promise((resolve) => (finish = resolve));
      },
    },
  });
  return { calls, written, sent, heard, picked, line: (l: unknown) => line(JSON.stringify(l)), finish: (t: string) => finish(t) };
}

const pcm = (...v: number[]) => Buffer.from(Int16Array.from(v).buffer).toString('base64');

test('a hold the model takes is recorded, its audio kept from the page, and its words told after release', async () => {
  const v = shell(true);
  v.calls.listen(top, 'en-KR');
  v.line({ ev: 'started' });
  v.line({ ev: 'audio', pcm: pcm(1, 2) });
  v.line({ ev: 'level', db: -20 });
  v.line({ ev: 'audio', pcm: pcm(-3) });
  v.calls.end(top, 'stop');
  v.line({ ev: 'ended', reason: 'stopped' });
  assert.deepEqual(v.written, [{ op: 'record' }, { op: 'stop' }]);
  assert.deepEqual([...v.heard[0]], [1, 2, -3]);
  v.finish('pull request 올려 줘');
  await tick();
  assert.deepEqual(v.sent, [
    { ev: 'started' },
    { ev: 'level', db: -20 },
    { ev: 'recognising' },
    { ev: 'final', text: 'pull request 올려 줘' },
    { ev: 'ended', reason: 'stopped' },
  ]);
});

test('a cancel while the words are made drops them; a hold the model does not take listens as before', async () => {
  const v = shell(true);
  v.calls.listen(top, 'en-KR');
  v.line({ ev: 'started' });
  v.calls.end(top, 'stop');
  v.line({ ev: 'ended', reason: 'stopped' });
  v.calls.end(top, 'cancel');
  v.line({ ev: 'ended', reason: 'cancelled' });
  v.finish('late');
  await tick();
  assert.deepEqual(v.sent.at(-1), { ev: 'ended', reason: 'cancelled' });
  assert.ok(!v.sent.some((e) => e.ev === 'final'));
  const apple = shell(false);
  apple.calls.listen(top, 'ko-KR');
  apple.line({ ev: 'audio', pcm: pcm(1) });
  assert.deepEqual(apple.written, [{ op: 'listen', lang: 'ko-KR' }]);
  assert.deepEqual(apple.sent, []);
});

test('the late end of the hold before, cancelled as a new one began, leaves the new hold its audio', async () => {
  const v = shell(true);
  v.calls.listen(top, 'en-KR');
  v.line({ ev: 'started' });
  v.calls.end(top, 'cancel');
  v.calls.listen(top, 'en-KR');
  v.line({ ev: 'ended', reason: 'cancelled' });
  v.line({ ev: 'started' });
  v.line({ ev: 'audio', pcm: pcm(7) });
  v.line({ ev: 'ended', reason: 'stopped' });
  assert.deepEqual([...v.heard[0]], [7]);
});

test('the engine calls are checked: fast is not built yet', () => {
  const v = shell(true);
  assert.deepEqual(v.calls.setHearing(top, 'apple'), { ok: true });
  assert.equal(v.calls.setHearing(top, 'fast').ok, false);
  assert.equal(v.calls.setHearing(top, 'loud').ok, false);
  assert.equal(v.calls.hearingModel(top, 'later').ok, false);
  assert.deepEqual(v.picked, ['apple']);
  assert.equal(v.calls.hearing(top).ok, true);
});
