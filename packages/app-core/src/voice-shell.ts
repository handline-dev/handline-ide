// The Mac app's speech as window.handline.voice gives it (apps/electron/src/voice.ts), and the speaker and listener the reader and
// dictation run on, made from it.
import type { Fail } from '#src/shell.ts';
import type { Heard, Listener, Refused } from '#src/voice-dictation.ts';
import type { Speaker } from '#src/voice-reader.ts';
import type { VoiceInfo } from '#src/voice-text.ts';

export type ShellVoiceEvent = Heard | { ev: 'said'; n: number; error?: string };

type Done = Promise<{ ok: true } | Fail<'bad_request' | 'unavailable'>>;

export interface ShellVoice {
  /** The system's first preferred language, e.g. en-KR: what dictation listens for and what Latin text is read in. */
  language(): Promise<{ ok: true; language: string } | Fail<'bad_request' | 'unavailable'>>;
  listen(lang: string): Done;
  /** stop keeps the words heard (their last finals come, then ended); cancel drops them. */
  end(how: 'stop' | 'cancel'): Done;
  voices(): Promise<{ ok: true; voices: VoiceInfo[] } | Fail<'bad_request' | 'unavailable'>>;
  /** Speaks one text; `said` with the same `n` tells when it is spoken. */
  say(a: { n: number; text: string; voice: string | null; lang: string }): Done;
  speech(what: 'pause' | 'resume' | 'hush'): Done;
  openSettings(what: Refused): Done;
  onEvent(f: (e: ShellVoiceEvent) => void): () => void;
}

/** The reader's speaker on the Mac app. */
export function shellSpeaker(v: ShellVoice): Speaker {
  let n = 0;
  const waiting = new Map<number, (error?: string) => void>();
  v.onEvent((e) => {
    if (e.ev !== 'said') return;
    const done = waiting.get(e.n);
    waiting.delete(e.n);
    done?.(e.error);
  });
  return {
    voices: async () => {
      const r = await v.voices();
      return r.ok ? r.voices : [];
    },
    say(text, o, done) {
      const mine = ++n;
      waiting.set(mine, done);
      void v.say({ n: mine, text, ...o }).then((r) => {
        if (!r.ok && waiting.delete(mine)) done(r.message);
      });
    },
    pause: () => void v.speech('pause'),
    resume: () => void v.speech('resume'),
    stop() {
      waiting.clear();
      void v.speech('hush');
    },
  };
}

/** The dictation's listener on the Mac app. A call the shell refuses is told as a failure, a refused cancel as its end. */
export function shellListener(v: ShellVoice): Listener {
  const ears = new Set<(e: Heard) => void>();
  const tell = (e: Heard) => ears.forEach((f) => f(e));
  v.onEvent((e) => {
    if (e.ev !== 'said') tell(e);
  });
  const call = (p: Done, refused: (message: string) => Heard) =>
    void p.then((r) => {
      if (!r.ok) tell(refused(r.message));
    });
  const failed = (message: string): Heard => ({ ev: 'failed', message });
  return {
    listen: (lang) => call(v.listen(lang), failed),
    stop: () => call(v.end('stop'), failed),
    cancel: () => call(v.end('cancel'), () => ({ ev: 'ended', reason: 'cancelled' })),
    on(f) {
      ears.add(f);
      return () => void ears.delete(f);
    },
    openSettings: (what) => void v.openSettings(what),
  };
}
