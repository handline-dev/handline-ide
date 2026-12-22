import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import test, { after } from 'node:test';
import type { ShellVoiceEvent } from '@handline/app-core/voice';
import type { Sender } from '#src/bridge.ts';
import type { ModelState, VoiceModel } from '#src/voice/model.ts';
import { LICENCE, NaturalVoice, readPrefs, type Answer, type Ask, type NaturalState } from '#src/voice/natural.ts';
import { ShellVoiceCalls } from '#src/voice/calls.ts';

const root = fs.mkdtempSync(path.join(os.tmpdir(), 'hl-vn-'));
after(() => fs.rmSync(root, { recursive: true, force: true }));

let n = 0;
function make({ ready = true, available = true } = {}) {
  const dir = path.join(root, `d${++n}`);
  let state: ModelState = ready ? { state: 'ready' } : { state: 'none' };
  let modelChanged: (s: ModelState) => void = () => {};
  const model = {
    state: () => state,
    folder: () => (state.state === 'ready' ? '/model' : null),
    onChange: (f: (s: ModelState) => void) => void (modelChanged = f),
    download: async () => {},
    cancel: () => {},
    remove: () => void (state = { state: 'none' }),
  } as unknown as VoiceModel;
  const asked: Ask[] = [];
  const played: { file: string; paused: boolean; stopped: boolean; end: (error?: string) => void }[] = [];
  const told: NaturalState[] = [];
  let answer: (a: Answer) => void = () => {};
  let exit: () => void = () => {};
  let workers = 0;
  let killed = 0;
  const voice = new NaturalVoice({
    model,
    available,
    prefsFile: path.join(dir, 'natural.json'),
    tmp: path.join(dir, 'tmp'),
    startWorker: () => {
      workers++;
      return {
        ask: (a) => void asked.push(a),
        onAnswer: (f) => void (answer = f),
        onExit: (f) => void (exit = f),
        kill: () => void killed++,
      };
    },
    play: (file) => {
      let end: (error?: string) => void = () => {};
      const done = new Promise<void>((resolve, reject) => (end = (error) => (error ? reject(new Error(error)) : resolve())));
      const p = { file, paused: false, stopped: false, end };
      played.push(p);
      return {
        pause: () => void (p.paused = true),
        resume: () => void (p.paused = false),
        stop: () => {
          p.stopped = true;
          end();
        },
        done,
      };
    },
    changed: (s) => void told.push(s),
  });
  return {
    voice,
    dir,
    asked,
    played,
    told,
    answer: (a: Answer) => answer(a),
    exit: () => exit(),
    workers: () => workers,
    killed: () => killed,
    setModel: (s: ModelState) => modelChanged((state = s)),
  };
}

const tick = () => new Promise((r) => setTimeout(r, 0));

test('the picked voice, speed, the first ask and the licence a download agreed to are kept per Mac; a bad file reads as the defaults', () => {
  const v = make();
  assert.deepEqual(v.voice.state(), {
    voice: 'system',
    speed: 1.2,
    asked: false,
    agreed: false,
    available: true,
    model: { state: 'ready' },
  });
  v.voice.set({ voice: 'M3', speed: 1.5, asked: true });
  assert.deepEqual(readPrefs(path.join(v.dir, 'natural.json')), { voice: 'M3', speed: 1.5, asked: true, agreed: null });
  assert.deepEqual(v.told.at(-1), { voice: 'M3', speed: 1.5, asked: true, agreed: false, available: true, model: { state: 'ready' } });
  void v.voice.download();
  assert.equal(readPrefs(path.join(v.dir, 'natural.json')).agreed?.licence, LICENCE);
  assert.equal(v.voice.state().agreed, true);
  fs.writeFileSync(path.join(v.dir, 'natural.json'), JSON.stringify({ voice: 'X9', speed: 4, asked: 'yes' }));
  assert.deepEqual(readPrefs(path.join(v.dir, 'natural.json')), { voice: 'system', speed: 1.2, asked: false, agreed: null });
});

test('it reads a language the model knows once a preset is picked and the model is here; else the system voice does', () => {
  const v = make();
  assert.equal(v.voice.handles('ko-KR'), false);
  v.voice.set({ voice: 'F2' });
  assert.equal(v.voice.handles('ko-KR'), true);
  assert.equal(v.voice.handles('en-US'), true);
  assert.equal(v.voice.handles('zh-CN'), false);
  v.setModel({ state: 'none' });
  assert.equal(v.voice.handles('ko-KR'), false);
  const intel = make({ available: false });
  intel.voice.set({ voice: 'F2' });
  assert.equal(intel.voice.handles('ko-KR'), false);
});

test('a sentence is spoken by the worker with the preset and speed under its own id, played, and told once heard', async () => {
  const v = make();
  v.voice.set({ voice: 'M1', speed: 1.5 });
  const heard: string[] = [];
  v.voice.say({ text: '안녕하세요.', lang: 'ko-KR' }, (e) => heard.push(e ?? 'ok'));
  assert.equal(v.workers(), 1);
  assert.deepEqual(
    { ...v.asked[0], out: path.basename(v.asked[0].out) },
    { id: 1, text: '안녕하세요.', sid: 5, speed: 1.5, lang: 'ko', out: 'say-1.wav' },
  );
  v.answer({ id: 1, ok: true });
  assert.equal(v.played[0].file, v.asked[0].out);
  assert.equal(heard.length, 0);
  v.played[0].end();
  await tick();
  assert.deepEqual(heard, ['ok']);
  v.voice.say({ text: 'Next.', lang: 'en-US' }, (e) => heard.push(e ?? 'ok'));
  assert.equal(v.workers(), 1);
  assert.equal(v.asked[1].id, 2);
  v.answer({ id: 1, ok: true });
  assert.equal(v.played.length, 1);
  v.answer({ id: 2, ok: false, error: 'no natural voice for en' });
  assert.deepEqual(heard, ['ok', 'no natural voice for en']);
});

test('pause holds a sentence still being made; hush drops it with nothing told; a worker that dies tells the one it held', async () => {
  const v = make();
  v.voice.set({ voice: 'F1' });
  const heard: string[] = [];
  v.voice.say({ text: 'One.', lang: 'en' }, (e) => heard.push(e ?? 'ok'));
  v.voice.pause();
  v.answer({ id: 1, ok: true });
  assert.equal(v.played[0].paused, true);
  v.voice.resume();
  assert.equal(v.played[0].paused, false);
  v.voice.hush();
  assert.equal(v.played[0].stopped, true);
  v.voice.say({ text: 'Two.', lang: 'en' }, (e) => heard.push(e ?? 'ok'));
  v.voice.hush();
  v.answer({ id: 2, ok: true });
  assert.equal(v.played.length, 1);
  v.voice.say({ text: 'Three.', lang: 'en' }, (e) => heard.push(e ?? 'ok'));
  v.exit();
  await tick();
  assert.deepEqual(heard, ['the natural voice stopped']);
});

test('one sentence is prepared during playback and plays only when requested, in order', async () => {
  const v = make();
  v.voice.set({ voice: 'F1' });
  const heard: string[] = [];
  const say = (text: string, nextText?: string) => v.voice.say({ text, lang: 'en', nextText }, (error) => heard.push(error ?? text));

  say('One.', 'Two.');
  assert.deepEqual(
    v.asked.map(({ text }) => text),
    ['One.'],
  );
  v.answer({ id: 1, ok: true });
  assert.deepEqual(
    v.asked.map(({ text }) => text),
    ['One.', 'Two.'],
  );
  v.answer({ id: 2, ok: true });
  assert.deepEqual(
    v.played.map(({ file }) => file),
    [v.asked[0].out],
  );
  v.played[0].end();
  await tick();
  assert.equal(v.played.length, 1);

  say('Two.', 'Three.');
  assert.deepEqual(
    v.asked.map(({ text }) => text),
    ['One.', 'Two.', 'Three.'],
  );
  v.played[1].end();
  await tick();
  say('Three.');
  assert.equal(v.asked.length, 3);
  assert.equal(v.played.length, 2);
  v.answer({ id: 3, ok: true });
  assert.deepEqual(
    v.played.map(({ file }) => file),
    v.asked.map(({ out }) => out),
  );
  v.played[2].end();
  await tick();
  assert.deepEqual(heard, ['One.', 'Two.', 'Three.']);
});

test('hush drops the prepared sentence even if its answer arrives during a new reading of the same text', async () => {
  const v = make();
  v.voice.set({ voice: 'F1' });
  const heard: string[] = [];
  v.voice.say({ text: 'One.', lang: 'en', nextText: 'Two.' }, () => heard.push('old'));
  v.answer({ id: 1, ok: true });
  v.voice.hush();
  assert.equal(v.played[0].stopped, true);
  v.voice.say({ text: 'Two.', lang: 'en' }, () => heard.push('new'));
  assert.deepEqual(
    v.asked.map(({ text }) => text),
    ['One.', 'Two.', 'Two.'],
  );
  v.answer({ id: 2, ok: true });
  assert.equal(v.played.length, 1);
  v.answer({ id: 3, ok: true });
  assert.equal(v.played[1].file, v.asked[2].out);
  v.played[1].end();
  await tick();
  assert.deepEqual(heard, ['new']);
});

test('a worker lost during lookahead leaves the current audio playing and the next say starts a fresh worker', async () => {
  const v = make();
  v.voice.set({ voice: 'F1' });
  const heard: string[] = [];
  v.voice.say({ text: 'One.', lang: 'en', nextText: 'Two.' }, (error) => heard.push(error ?? 'One.'));
  v.answer({ id: 1, ok: true });
  v.exit();
  assert.equal(v.played[0].stopped, false);
  v.played[0].end();
  await tick();
  assert.deepEqual(heard, ['One.']);
  v.voice.say({ text: 'Two.', lang: 'en' }, () => {});
  assert.equal(v.workers(), 2);
  assert.deepEqual(
    v.asked.map(({ text }) => text),
    ['One.', 'Two.', 'Two.'],
  );
});

test('the system voice picked, or the model gone, ends the worker and tells the sentence it held', () => {
  const v = make();
  v.voice.set({ voice: 'F1' });
  const heard: string[] = [];
  v.voice.say({ text: 'One.', lang: 'en' }, (e) => heard.push(e ?? 'ok'));
  v.voice.set({ voice: 'system' });
  assert.equal(v.killed(), 1);
  assert.deepEqual(heard, ['the natural voice stopped']);
  v.voice.set({ voice: 'F1' });
  v.voice.say({ text: 'Two.', lang: 'en' }, () => {});
  v.voice.remove();
  assert.equal(v.killed(), 2);
});

test('the shell sends what the natural voice handles to it, the rest to the helper, and checks its calls', async () => {
  const ORIGIN = 'http://127.0.0.1:5000';
  const top: Sender = { senderFrame: { url: `${ORIGIN}/`, parent: null } };
  const v = make();
  const written: unknown[] = [];
  const sent: ShellVoiceEvent[] = [];
  const calls = new ShellVoiceCalls(ORIGIN, {
    platform: 'darwin',
    helper: '/bin/handline-voice',
    start: () => ({ write: (l) => void written.push(JSON.parse(l)), onLine: () => {}, onExit: () => {} }),
    languages: () => ['ko-KR'],
    send: (e) => void sent.push(e),
    openExternal: async () => {},
    natural: v.voice,
  });
  assert.deepEqual(calls.setNatural(top, { voice: 'F4', speed: 0.8 }), { ok: true });
  assert.equal(calls.setNatural(top, { speed: 2 }).ok, false);
  assert.equal(calls.setNatural(top, { voice: 'F6' }).ok, false);
  assert.equal(calls.setNatural(top, { asked: false }).ok, false);
  assert.equal(calls.setNatural(top, { loud: true }).ok, false);
  assert.equal(calls.naturalModel(top, 'format').ok, false);
  assert.equal(calls.say(top, { n: 1, text: '안녕.', voice: null, lang: 'ko-KR', nextText: 'x'.repeat(4001) }).ok, false);
  assert.deepEqual(calls.say(top, { n: 1, text: '안녕.', voice: null, lang: 'ko-KR', nextText: '다음.' }), { ok: true });
  assert.deepEqual(written, []);
  v.answer({ id: 1, ok: true });
  assert.equal(v.asked[1].text, '다음.');
  v.answer({ id: 2, ok: false, error: 'boom' });
  v.played[0].end();
  await tick();
  calls.say(top, { n: 2, text: '다음.', voice: null, lang: 'ko-KR' });
  assert.deepEqual(sent, [
    { ev: 'said', n: 1 },
    { ev: 'said', n: 2, error: 'boom' },
  ]);
  calls.say(top, { n: 3, text: '你好.', voice: null, lang: 'zh-CN', nextText: '下一个.' });
  assert.deepEqual(written, [{ op: 'say', n: 3, text: '你好.', voice: null, lang: 'zh-CN', speed: 0.8 }]);
  assert.deepEqual((calls.natural(top) as { natural: NaturalState }).natural.voice, 'F4');
});
