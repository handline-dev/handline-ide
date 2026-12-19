import assert from 'node:assert/strict';
import { test } from 'node:test';
import { createReader, type ReaderState, type Speaker } from '#src/voice-reader.ts';

function fakeSpeaker() {
  const said: { text: string; voice: string | null; lang: string; done: (e?: string) => void }[] = [];
  const calls: string[] = [];
  const speaker: Speaker = {
    voices: async () => [
      { id: 'ko.yuna', name: 'Yuna', lang: 'ko-KR', quality: 1 },
      { id: 'en.sam', name: 'Samantha', lang: 'en-US', quality: 1 },
    ],
    say: (text, o, done) => said.push({ text, ...o, done }),
    pause: () => calls.push('pause'),
    resume: () => calls.push('resume'),
    stop: () => calls.push('stop'),
  };
  return { speaker, said, calls };
}

function setup() {
  const f = fakeSpeaker();
  let t = 0;
  const ticks: (() => void)[] = [];
  const reader = createReader(f.speaker, {
    device: 'en-KR',
    now: () => t,
    every: (fn) => {
      ticks.push(fn);
      return () => ticks.splice(ticks.indexOf(fn), 1);
    },
  });
  const seen: ReaderState[] = [];
  reader.subscribe((s) => seen.push(s));
  return { ...f, reader, seen, ticks, at: (ms: number) => (t = ms) };
}

test('speak reads sentence by sentence in a voice of the text language, then goes idle', async () => {
  const r = setup();
  await r.reader.speak('m1', '안녕하세요. 반갑습니다.\n```\ncode\n```');
  assert.deepEqual(
    r.said.map((s) => [s.text, s.voice]),
    [['안녕하세요.', 'ko.yuna']],
  );
  assert.equal(r.reader.state().status, 'speaking');
  assert.equal(r.reader.state().count, 2);
  r.at(1000);
  r.said[0].done();
  assert.equal(r.said[1].text, '반갑습니다.');
  assert.equal(r.reader.state().index, 1);
  r.at(2000);
  r.said[1].done();
  assert.equal(r.reader.state().status, 'idle');
  assert.equal(r.ticks.length, 0);
});

test('elapsed stops while paused, and the total learns the voice pace', async () => {
  const r = setup();
  await r.reader.speak('m1', 'One two three four. One two three four.');
  assert.equal(r.reader.state().totalMs, Math.round((38 / 14) * 1000));
  r.at(500);
  r.reader.pause();
  r.at(5000);
  assert.equal(r.reader.state().elapsedMs, 500);
  assert.equal(r.reader.state().status, 'paused');
  r.reader.resume();
  r.at(5500);
  r.said[0].done();
  const s = r.reader.state();
  assert.equal(s.elapsedMs, 1000);
  assert.equal(s.totalMs, 2000, 'the second sentence, as long as the first, takes as long');
  assert.deepEqual(r.calls, ['pause', 'resume']);
});

test('a new message stops the one being read, and the old one cannot go on', async () => {
  const r = setup();
  await r.reader.speak('m1', 'First one. More.');
  const old = r.said[0];
  await r.reader.speak('m2', 'Second.');
  assert.deepEqual(r.calls, ['stop']);
  old.done();
  assert.deepEqual(
    r.said.map((s) => s.text),
    ['First one.', 'Second.'],
  );
  assert.equal(r.reader.state().id, 'm2');
});

test('stop goes idle, and a speaker error ends the reading with it', async () => {
  const r = setup();
  await r.reader.speak('m1', 'Hello. There.');
  r.reader.stop();
  assert.equal(r.reader.state().status, 'idle');
  r.said[0].done();
  assert.equal(r.said.length, 1);
  await r.reader.speak('m2', 'Hello.');
  r.said[1].done('no voice');
  assert.equal(r.reader.state().error, 'no voice');
});

test('a message with nothing to read stays idle', async () => {
  const r = setup();
  await r.reader.speak('m1', '```\nonly code\n```');
  assert.equal(r.said.length, 0);
  assert.equal(r.reader.state().status, 'idle');
});

test('a pause between two sentences holds the next one until resume', async () => {
  const r = setup();
  await r.reader.speak('m1', 'One. Two.');
  r.reader.pause();
  r.said[0].done();
  assert.equal(r.said.length, 1);
  assert.equal(r.reader.state().status, 'paused');
  r.reader.resume();
  assert.deepEqual(
    r.said.map((s) => s.text),
    ['One.', 'Two.'],
  );
  assert.deepEqual(r.calls, ['pause']);
});

test('stop while the voices are still looked up keeps the reading from starting', async () => {
  const r = setup();
  const going = r.reader.speak('m1', 'Hello.');
  r.reader.stop();
  await going;
  assert.equal(r.said.length, 0);
  assert.equal(r.reader.state().status, 'idle');
});
