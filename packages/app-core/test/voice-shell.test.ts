import assert from 'node:assert/strict';
import { test } from 'node:test';
import { voiceOfShell } from '#src/voice.ts';
import type { Heard } from '#src/voice-dictation.ts';
import { shellListener, shellSpeaker, type ShellVoice, type ShellVoiceEvent } from '#src/voice-shell.ts';

function fakeShell(refuse = new Set<string>()) {
  const calls: unknown[] = [];
  let push: (e: ShellVoiceEvent) => void = () => undefined;
  const answer = async (name: string, arg?: unknown) => {
    calls.push(arg === undefined ? name : [name, arg]);
    return refuse.has(name) ? { ok: false as const, code: 'unavailable' as const, message: `${name} refused` } : { ok: true as const };
  };
  const v: ShellVoice = {
    language: async () => ({ ok: true, language: 'ko-KR' }),
    listen: (lang) => answer('listen', lang),
    end: (how) => answer(how),
    voices: async () => ({ ok: true, voices: [{ id: 'y', name: 'Yuna', lang: 'ko-KR', quality: 1 }] }),
    say: (a) => answer('say', a),
    speech: (what) => answer(what),
    openSettings: (what) => answer('settings', what),
    natural: async () => ({ ok: false, code: 'unavailable', message: 'none' }),
    setNatural: (p) => answer('setNatural', p),
    naturalModel: (what) => answer('naturalModel', what),
    hearing: async () => ({ ok: false, code: 'unavailable', message: 'none' }),
    setHearing: (engine) => answer('setHearing', engine),
    setHearingLanguage: (language) => answer('setHearingLanguage', language),
    hearingModel: (what) => answer('hearingModel', what),
    onEvent: (f) => {
      push = f;
      return () => undefined;
    },
  };
  return { v, calls, push: (e: ShellVoiceEvent) => push(e) };
}

const tick = () => new Promise((r) => setTimeout(r, 0));

test('the speaker numbers each text and calls its done when the shell says it was spoken', async () => {
  const s = fakeShell();
  const speaker = shellSpeaker(s.v);
  const done: (string | undefined)[] = [];
  speaker.say('하나.', { voice: 'y', lang: 'ko-KR' }, (e) => done.push(e ?? 'ok'));
  s.push({ ev: 'said', n: 1 });
  s.push({ ev: 'said', n: 1 });
  speaker.say('둘.', { voice: null, lang: 'ko-KR' }, (e) => done.push(e ?? 'ok'));
  speaker.stop();
  s.push({ ev: 'said', n: 2 });
  assert.deepEqual(done, ['ok']);
  assert.deepEqual(s.calls[0], ['say', { n: 1, text: '하나.', voice: 'y', lang: 'ko-KR' }]);
  assert.equal(s.calls.at(-1), 'hush');
});

test('a say the shell refuses is done with its reason', async () => {
  const s = fakeShell(new Set(['say']));
  const done: (string | undefined)[] = [];
  shellSpeaker(s.v).say('x', { voice: null, lang: 'en' }, (e) => done.push(e));
  await tick();
  assert.deepEqual(done, ['say refused']);
});

test('the listener passes the shell events on, and a refused call is told', async () => {
  const s = fakeShell(new Set(['listen', 'cancel']));
  const listener = shellListener(s.v);
  const heard: Heard[] = [];
  listener.on((e) => heard.push(e));
  s.push({ ev: 'said', n: 3 });
  s.push({ ev: 'level', db: -20 });
  listener.listen('ko-KR');
  listener.cancel();
  await tick();
  assert.deepEqual(heard, [
    { ev: 'level', db: -20 },
    { ev: 'failed', message: 'listen refused' },
    { ev: 'ended', reason: 'cancelled' },
  ]);
});

test('voiceOfShell listens in the system language, and a hold stops the reading', async () => {
  const s = fakeShell();
  const { reader, dictation } = await voiceOfShell(s.v);
  await reader.speak('m1', '안녕하세요. 다음 문장입니다.');
  assert.deepEqual(s.calls[0], ['say', { n: 1, text: '안녕하세요.', voice: 'y', lang: 'ko-KR', nextText: '다음 문장입니다.' }]);
  dictation.start();
  assert.equal(reader.state().status, 'idle');
  assert.deepEqual(s.calls.slice(-2), ['hush', ['listen', 'ko-KR']]);
});
