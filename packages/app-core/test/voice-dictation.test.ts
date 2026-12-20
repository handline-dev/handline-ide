import assert from 'node:assert/strict';
import { test } from 'node:test';
import { createDictation, joinHeard, levelOf, type Heard, type Listener } from '#src/voice-dictation.ts';

function setup(device = 'ko-KR') {
  const sent: string[] = [];
  let hear: (e: Heard) => void = () => undefined;
  const listener: Listener = {
    listen: (lang) => sent.push(`listen ${lang}`),
    stop: () => sent.push('stop'),
    cancel: () => sent.push('cancel'),
    on: (f) => {
      hear = f;
      return () => undefined;
    },
    openSettings: (what) => sent.push(`settings ${what}`),
  };
  const timers: (() => void)[] = [];
  let readerStops = 0;
  const d = createDictation(listener, {
    device,
    reader: { stop: () => readerStops++ },
    wait: (f) => {
      timers.push(f);
      return () => timers.splice(timers.indexOf(f), 1);
    },
  });
  return { d, sent, hear: (e: Heard) => hear(e), timers, readerStops: () => readerStops };
}

test('a hold listens in the device language, shows the words as they come, and answers them on release', async () => {
  const t = setup();
  t.d.start();
  assert.equal(t.readerStops(), 1, 'the reader stops so the microphone does not hear it');
  assert.deepEqual(t.sent, ['listen ko-KR']);
  t.hear({ ev: 'started' });
  t.hear({ ev: 'partial', text: '안녕' });
  assert.equal(t.d.state().text, '안녕');
  t.hear({ ev: 'final', text: '안녕하세요.' });
  t.hear({ ev: 'partial', text: ' 오늘' });
  assert.equal(t.d.state().text, '안녕하세요. 오늘');
  const words = t.d.stop();
  assert.equal(t.d.state().status, 'finishing');
  t.hear({ ev: 'final', text: ' 오늘 회의는.' });
  t.hear({ ev: 'ended', reason: 'stopped' });
  assert.equal(await words, '안녕하세요. 오늘 회의는.');
  assert.equal(t.d.state().status, 'idle');
  assert.equal(t.timers.length, 0);
});

test('a release before the listener started stops it once it starts', async () => {
  const t = setup();
  t.d.start();
  const words = t.d.stop();
  assert.deepEqual(t.sent, ['listen ko-KR']);
  t.hear({ ev: 'started' });
  assert.deepEqual(t.sent, ['listen ko-KR', 'stop']);
  t.hear({ ev: 'ended', reason: 'stopped' });
  assert.equal(await words, '');
});

test('a stop that hears no end answers what it has and cancels the listener', async () => {
  const t = setup();
  t.d.start();
  t.hear({ ev: 'started' });
  t.hear({ ev: 'partial', text: 'hello' });
  const words = t.d.stop();
  t.timers[0]();
  assert.equal(await words, 'hello');
  assert.deepEqual(t.sent, ['listen ko-KR', 'stop', 'cancel']);
  t.d.start();
  t.hear({ ev: 'ended', reason: 'cancelled' });
  assert.equal(t.d.state().status, 'starting', 'the late answer to the cancel does not end the new hold');
});

test('the system time cap ends the hold and keeps the words', () => {
  const t = setup();
  t.d.start();
  t.hear({ ev: 'started' });
  t.hear({ ev: 'final', text: 'a long thought' });
  t.hear({ ev: 'ended', reason: 'limit' });
  assert.deepEqual([t.d.state().status, t.d.state().ended, t.d.state().text], ['idle', 'limit', 'a long thought']);
});

test('cancel drops the words; a refusal is told with its kind and opens its settings', () => {
  const t = setup();
  t.d.start();
  t.hear({ ev: 'started' });
  t.hear({ ev: 'partial', text: 'oops' });
  t.d.cancel();
  assert.deepEqual([t.d.state().status, t.d.state().text], ['idle', '']);
  t.d.start();
  t.hear({ ev: 'ended', reason: 'cancelled' });
  t.hear({ ev: 'denied', what: 'microphone' });
  assert.equal(t.d.state().denied, 'microphone');
  t.d.openSettings();
  assert.equal(t.sent.at(-1), 'settings microphone');
});

test('levelOf rises at once and falls back gently', () => {
  assert.equal(levelOf(-80, 0), 0);
  assert.equal(levelOf(-10, 0), 1);
  assert.equal(levelOf(-100, 1), 0.6);
});

test('joinHeard keeps one space between the pieces', () => {
  assert.equal(joinHeard(['Hello there.', ' The meeting'], ' starts '), 'Hello there. The meeting starts');
});

test('a hold started while the last one finishes answers the last stop with its own words', async () => {
  const t = setup();
  t.d.start();
  t.hear({ ev: 'started' });
  t.hear({ ev: 'final', text: 'first' });
  const words = t.d.stop();
  t.d.start();
  assert.equal(await words, 'first');
  assert.equal(t.d.state().text, '');
});

test('a one-language listener hears in the script the person wrote last, else in the device language', () => {
  const t = setup('en-KR');
  t.d.start();
  t.d.note('이 브랜치 확인해 줘');
  t.d.note('  ');
  t.d.start();
  t.d.note('Please merge it');
  t.d.start();
  assert.deepEqual(t.sent, ['listen en-KR', 'cancel', 'listen ko-KR', 'cancel', 'listen en-KR']);
});

test('a listener that recognises after release gets its own longer wait, and its words end the hold', async () => {
  const t = setup();
  t.d.start();
  t.hear({ ev: 'started' });
  t.hear({ ev: 'level', db: -20 });
  const words = t.d.stop();
  assert.equal(t.timers.length, 1);
  t.hear({ ev: 'recognising' });
  assert.equal(t.timers.length, 1, 'the stop wait is replaced, not added to');
  assert.equal(t.d.state().status, 'finishing');
  assert.equal(t.d.state().level, 0);
  t.hear({ ev: 'final', text: '이 브랜치 merge 해 주세요.' });
  t.hear({ ev: 'ended', reason: 'stopped' });
  assert.equal(await words, '이 브랜치 merge 해 주세요.');
  assert.equal(t.timers.length, 0);
});
