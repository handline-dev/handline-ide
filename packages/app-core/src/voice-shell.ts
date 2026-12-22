// The Mac app's speech as window.handline.voice gives it (apps/electron/src/voice/calls.ts), and the speaker and listener the reader and
// dictation run on, made from it.
import type { Fail } from '#src/shell.ts';
import type { Heard, Listener, Refused } from '#src/voice-dictation.ts';
import type { Speaker } from '#src/voice-reader.ts';
import type { VoiceInfo } from '#src/voice-text.ts';

/** The natural voice's ten presets: five female, five male. */
type NaturalPreset = 'F1' | 'F2' | 'F3' | 'F4' | 'F5' | 'M1' | 'M2' | 'M3' | 'M4' | 'M5';
/** Its model on this Mac: not here, coming (bytes), here, or a download that failed. */
type NaturalModel =
  { state: 'none' } | { state: 'downloading'; got: number; total: number } | { state: 'ready' } | { state: 'failed'; message: string };
/** The voice picked on this Mac (the system's or a natural preset), its speed (0.8 to 1.5), whether the first Listen offered the natural
 *  voice, whether the person agreed to the model's licence as it is now (a download agrees to it), whether this Mac can run it (Apple
 *  silicon), and its model. */
interface NaturalVoiceState {
  voice: 'system' | NaturalPreset;
  speed: number;
  asked: boolean;
  agreed: boolean;
  available: boolean;
  model: NaturalModel;
}

/** What hears a hold on this Mac: apple, the system's speech (live, one language); best, Qwen3-ASR on this Mac (words after release, the
 *  language found by itself), used once its model is here, apple until then; fast is a smaller model, not built yet. Kept per Mac. */
export type HearingEngine = 'apple' | 'fast' | 'best';
/** The engine picked, whether this Mac can run the models (Apple silicon), and the best model: a download starts by itself at the
 *  first hold with best picked, unless the person stopped one (`stopped`), which only their own download undoes. */
export interface HearingState {
  engine: HearingEngine;
  /** Apple's language, or null to use the page's language. */
  language: string | null;
  languages: string[];
  available: boolean;
  stopped: boolean;
  model: NaturalModel;
}

export type ShellVoiceEvent =
  | Heard
  | { ev: 'said'; n: number; error?: string }
  | { ev: 'natural'; natural: NaturalVoiceState }
  | { ev: 'hearing'; hearing: HearingState };

type Done = Promise<{ ok: true } | Fail<'bad_request' | 'unavailable'>>;

export interface ShellVoice {
  /** The system's first preferred language, e.g. en-KR: what dictation listens for and what Latin text is read in. */
  language(): Promise<{ ok: true; language: string } | Fail<'bad_request' | 'unavailable'>>;
  listen(lang: string): Done;
  /** stop keeps the words heard (their last finals come, then ended); cancel drops them. */
  end(how: 'stop' | 'cancel'): Done;
  voices(): Promise<{ ok: true; voices: VoiceInfo[] } | Fail<'bad_request' | 'unavailable'>>;
  /** Speaks one text and may prepare the next; `said` with the same `n` tells when the current text is spoken. */
  say(a: { n: number; text: string; voice: string | null; lang: string; nextText?: string }): Done;
  speech(what: 'pause' | 'resume' | 'hush'): Done;
  openSettings(what: Refused): Done;
  natural(): Promise<{ ok: true; natural: NaturalVoiceState } | Fail<'bad_request' | 'unavailable'>>;
  /** Picks the voice or speed, or notes the first Listen asked; read-aloud goes on through say. */
  setNatural(p: Partial<Pick<NaturalVoiceState, 'voice' | 'speed' | 'asked'>>): Done;
  /** Downloads this Mac's model, the person having agreed to its licence (kept with the date); its state comes as natural events.
   *  Or stops a download, or deletes the model. */
  naturalModel(what: 'download' | 'cancel' | 'remove'): Done;
  hearing(): Promise<{ ok: true; hearing: HearingState } | Fail<'bad_request' | 'unavailable'>>;
  /** Picks the engine; fast answers unavailable until it is built. */
  setHearing(engine: HearingEngine): Done;
  setHearingLanguage(language: string | null): Done;
  /** Downloads the best model, stops its download (no download starts by itself after that), or deletes it; its state comes as hearing
   *  events. */
  hearingModel(what: 'download' | 'cancel' | 'remove'): Done;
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
    say(text, { nextText, ...o }, done) {
      const mine = ++n;
      waiting.set(mine, done);
      void v.say({ n: mine, text, ...o, ...(nextText === undefined ? {} : { nextText }) }).then((r) => {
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
    if (e.ev !== 'said' && e.ev !== 'natural' && e.ev !== 'hearing') tell(e);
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
