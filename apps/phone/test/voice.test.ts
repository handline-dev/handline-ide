import { describe, expect, test, vi } from 'vitest';
import type { Heard } from '@handline/app-core/voice';

vi.mock('expo-speech', () => ({ VoiceQuality: { Default: 'Default', Enhanced: 'Enhanced' } }));

const { phoneListener, phoneSpeaker } = await import('#src/voice.ts');

describe('phone voice', () => {
  test('the listener passes calls to the module, hears its events, and tells a refused call', async () => {
    let hear: (e: Heard) => void = () => undefined;
    const calls: string[] = [];
    const listener = phoneListener({
      language: () => 'ko-KR',
      listen: async (lang) => void calls.push(`listen ${lang}`),
      stop: async () => Promise.reject(new Error('not listening')),
      cancel: async () => Promise.reject(new Error('gone')),
      openSettings: async () => void calls.push('settings'),
      addListener: (_e, f) => {
        hear = f;
        return { remove: () => undefined };
      },
    });
    const heard: Heard[] = [];
    listener.on((e) => heard.push(e));
    listener.listen('ko-KR');
    hear({ ev: 'partial', text: '안녕' });
    listener.stop();
    listener.cancel();
    listener.openSettings('microphone');
    await new Promise((r) => setTimeout(r, 0));
    expect(calls).toEqual(['listen ko-KR', 'settings']);
    expect(heard).toEqual([
      { ev: 'partial', text: '안녕' },
      { ev: 'failed', message: 'not listening' },
      { ev: 'ended', reason: 'cancelled' },
    ]);
  });

  test('the speaker speaks through expo-speech in the picked voice and calls done once spoken', async () => {
    const spoken: { text: string; o: Record<string, unknown> }[] = [];
    const speaker = phoneSpeaker({
      speak: (text, o) => void spoken.push({ text, o: o as Record<string, unknown> }),
      stop: async () => undefined,
      pause: async () => undefined,
      resume: async () => undefined,
      getAvailableVoicesAsync: async () => [
        { identifier: 'com.apple.voice.enhanced.ko-KR.Yuna', name: 'Yuna', language: 'ko-KR', quality: 'Enhanced' as never },
      ],
    });
    expect(await speaker.voices()).toEqual([{ id: 'com.apple.voice.enhanced.ko-KR.Yuna', name: 'Yuna', lang: 'ko-KR', quality: 2 }]);
    const done = vi.fn();
    speaker.say('안녕하세요.', { voice: null, lang: 'ko-KR' }, done);
    expect(spoken[0].o.language).toBe('ko-KR');
    expect('voice' in spoken[0].o).toBe(false);
    (spoken[0].o.onDone as () => void)();
    (spoken[0].o.onError as (e: Error) => void)(new Error('no voice'));
    expect(done.mock.calls).toEqual([[], ['no voice']]);
  });
});
