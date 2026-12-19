// The phone's speech for the chat: push-to-talk through the voice module (modules/handline-link Dictation.swift, on the device), and
// reading aloud through expo-speech with the system's voices. One reader and one dictation for the app: a hold stops the reading.
import * as Speech from 'expo-speech';
import { type Heard, type Listener, type Speaker, type Voice, createVoice } from '@handline/app-core/voice';

/** The voice module as it is given (modules/handline-link HandlineVoiceModule.swift). */
export interface NativeVoice {
  /** The phone's first preferred language, e.g. ko-KR. */
  language(): string;
  listen(lang: string): Promise<void>;
  stop(): Promise<void>;
  cancel(): Promise<void>;
  /** This app's page in Settings, where a refused microphone or speech recognition is given back. */
  openSettings(): Promise<void>;
  addListener(event: 'heard', f: (e: Heard) => void): { remove(): void };
}

export type PhoneSpeech = Pick<typeof Speech, 'speak' | 'stop' | 'pause' | 'resume' | 'getAvailableVoicesAsync'>;

export function phoneListener(n: NativeVoice): Listener {
  const ears = new Set<(e: Heard) => void>();
  const tell = (e: Heard) => ears.forEach((f) => f(e));
  n.addListener('heard', tell);
  const failed = (err: unknown) => tell({ ev: 'failed', message: err instanceof Error ? err.message : String(err) });
  return {
    listen: (lang) => void n.listen(lang).catch(failed),
    stop: () => void n.stop().catch(failed),
    cancel: () => void n.cancel().catch(() => tell({ ev: 'ended', reason: 'cancelled' })),
    on(f) {
      ears.add(f);
      return () => void ears.delete(f);
    },
    openSettings: () => void n.openSettings().catch(() => undefined),
  };
}

export function phoneSpeaker(s: PhoneSpeech): Speaker {
  return {
    voices: async () =>
      (await s.getAvailableVoicesAsync()).map((v) => ({
        id: v.identifier,
        name: v.name,
        lang: v.language,
        quality: v.quality === Speech.VoiceQuality.Enhanced ? 2 : 1,
      })),
    say(text, o, done) {
      s.speak(text, {
        language: o.lang,
        ...(o.voice !== null && { voice: o.voice }),
        onDone: () => done(),
        onError: (e) => done(e.message),
      });
    },
    pause: () => void s.pause(),
    resume: () => void s.resume(),
    stop: () => void s.stop(),
  };
}

let made: Voice | null = null;

/** The app's reader and dictation, made at first use. */
export function phoneVoice(native: NativeVoice): Voice {
  made ??= createVoice({ speaker: phoneSpeaker(Speech), listener: phoneListener(native), device: native.language() });
  return made;
}
