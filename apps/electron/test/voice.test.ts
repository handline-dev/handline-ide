import { test } from 'node:test';
import assert from 'node:assert/strict';
import type { ShellVoiceEvent } from '@handline/app-core/voice';
import type { Sender } from '#src/bridge.ts';
import { ShellVoiceCalls, type VoiceChild } from '#src/voice/calls.ts';

const ORIGIN = 'http://127.0.0.1:5000';
const top: Sender = { senderFrame: { url: `${ORIGIN}/`, parent: null } };
const other: Sender = { senderFrame: { url: 'http://evil.example/', parent: null } };

function make({ platform = 'darwin', helper = '/bin/handline-voice' }: { platform?: string; helper?: string | null } = {}) {
  const written: unknown[] = [];
  const sent: ShellVoiceEvent[] = [];
  const opened: string[] = [];
  let starts = 0;
  let line: (l: string) => void = () => undefined;
  let exit: () => void = () => undefined;
  const calls = new ShellVoiceCalls(ORIGIN, {
    platform,
    helper,
    start(): VoiceChild {
      starts++;
      return {
        write: (l) => void written.push(JSON.parse(l)),
        onLine: (f) => (line = f),
        onExit: (f) => (exit = f),
      };
    },
    languages: () => ['en-KR', 'ko-KR'],
    send: (e) => void sent.push(e),
    openExternal: async (url) => void opened.push(url),
    voicesMs: 20,
  });
  return { calls, written, sent, opened, starts: () => starts, line: (l: unknown) => line(JSON.stringify(l)), exit: () => exit() };
}

test('calls pass to the helper, started once, and its events go to the window', () => {
  const v = make();
  assert.deepEqual(v.calls.listen(top, 'ko-KR'), { ok: true });
  assert.deepEqual(v.calls.end(top, 'stop'), { ok: true });
  assert.deepEqual(v.calls.say(top, { n: 1, text: '안녕하세요.', voice: null, lang: 'ko-KR' }), { ok: true });
  assert.deepEqual(v.calls.speech(top, 'pause'), { ok: true });
  assert.equal(v.starts(), 1);
  assert.deepEqual(v.written, [
    { op: 'listen', lang: 'ko-KR' },
    { op: 'stop' },
    { op: 'say', n: 1, text: '안녕하세요.', voice: null, lang: 'ko-KR', speed: 1 },
    { op: 'pause' },
  ]);
  assert.deepEqual(v.calls.language(top), { ok: true, language: 'en-KR' });
  v.line({ ev: 'partial', text: '안녕' });
  v.line({ ev: 'secret', text: 'x' });
  assert.deepEqual(v.sent, [{ ev: 'partial', text: '안녕' }]);
});

test('a bad call, another page or a computer without the helper is refused', () => {
  const v = make();
  assert.equal(v.calls.listen(other, 'ko-KR').ok, false);
  assert.equal(v.calls.listen(top, 'ko KR; rm').ok, false);
  assert.equal(v.calls.end(top, 'later').ok, false);
  assert.equal(v.calls.say(top, { n: 1, text: 'x'.repeat(4001), voice: null, lang: 'en' }).ok, false);
  assert.equal(v.calls.say(top, { n: 1, text: 'x', voice: null, lang: 'en', extra: 1 }).ok, false);
  assert.equal(v.calls.speech(top, 'louder').ok, false);
  assert.deepEqual(v.written, []);
  const r = make({ platform: 'linux' }).calls.listen(top, 'en-US');
  assert.equal(r.ok === false && r.code, 'unavailable');
  assert.equal(make({ helper: null }).calls.listen(top, 'en-US').ok, false);
});

test('voices answers the helper list, or unavailable when it does not come', async () => {
  const v = make();
  const asked = v.calls.voices(top);
  v.line({ ev: 'voices', voices: [{ id: 'a', name: 'Yuna', lang: 'ko-KR', quality: 1 }] });
  assert.deepEqual(await asked, { ok: true, voices: [{ id: 'a', name: 'Yuna', lang: 'ko-KR', quality: 1 }] });
  const late = await v.calls.voices(top);
  assert.equal(late.ok === false && late.code, 'unavailable');
});

test('a helper that exits fails the hold and the unfinished reading, and starts again at the next call', () => {
  const v = make();
  v.calls.listen(top, 'en-US');
  v.calls.say(top, { n: 7, text: 'Hi.', voice: null, lang: 'en-US' });
  v.calls.say(top, { n: 8, text: 'There.', voice: null, lang: 'en-US' });
  v.line({ ev: 'said', n: 7 });
  v.exit();
  assert.deepEqual(v.sent, [
    { ev: 'said', n: 7 },
    { ev: 'said', n: 8, error: 'speech stopped' },
    { ev: 'failed', message: 'speech stopped' },
  ]);
  v.calls.listen(top, 'en-US');
  assert.equal(v.starts(), 2);
});

test('openSettings opens the privacy pane of what was refused', async () => {
  const v = make();
  assert.deepEqual(await v.calls.openSettings(top, 'microphone'), { ok: true });
  assert.equal((await v.calls.openSettings(top, 'camera')).ok, false);
  assert.deepEqual(v.opened, ['x-apple.systempreferences:com.apple.preference.security?Privacy_Microphone']);
});

test('reset cancels the hold and hushes the reading of a page that went away', () => {
  const v = make();
  v.calls.reset();
  assert.deepEqual(v.written, [], 'no helper started for nothing');
  v.calls.listen(top, 'en-US');
  v.calls.say(top, { n: 1, text: 'Hi.', voice: null, lang: 'en-US' });
  v.calls.reset();
  v.exit();
  assert.deepEqual(v.written.slice(2), [{ op: 'cancel' }, { op: 'hush' }]);
  assert.deepEqual(v.sent, [], 'what the page left is not told to the next one');
});
