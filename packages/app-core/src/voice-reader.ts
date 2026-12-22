// Reading a message aloud, one sentence at a time, on the platform's speaker (the Mac app's voice helper, expo-speech on the phone).
// One reader per app: speaking a new message stops the one before. The total time is a guess that learns how fast this voice reads.
import { languageOf, localeOf, pickVoice, sentences, speakable, type VoiceInfo } from '#src/voice-text.ts';

/** The platform's voices. `say` calls `done` once the text is spoken, never after `stop`. */
export interface Speaker {
  voices(): Promise<VoiceInfo[]>;
  say(text: string, o: { voice: string | null; lang: string; nextText?: string }, done: (error?: string) => void): void;
  pause(): void;
  resume(): void;
  stop(): void;
}

export interface ReaderState {
  status: 'idle' | 'speaking' | 'paused';
  /** The message being read, as the screen named it; null when idle. */
  id: string | null;
  /** The sentence being spoken, its place and how many there are. */
  sentence: string;
  index: number;
  count: number;
  /** Time spent speaking, pauses not counted, and the guess of the whole. */
  elapsedMs: number;
  totalMs: number;
  /** Why the last reading stopped short; null when it ended or was stopped. */
  error: string | null;
}

export interface Reader {
  speak(id: string, markdown: string): Promise<void>;
  pause(): void;
  resume(): void;
  stop(): void;
  state(): ReaderState;
  /** Called on each change, and each `tickMs` while speaking so the elapsed time moves. */
  subscribe(f: (s: ReaderState) => void): () => void;
}

export interface ReaderDeps {
  /** The device's language, e.g. ko-KR: the voice of a text whose letters do not say. */
  device: string;
  now?: () => number;
  every?: (f: () => void, ms: number) => () => void;
  tickMs?: number;
}

/** Characters a second before a voice has finished a sentence to measure by. */
const PACE: Record<string, number> = { ko: 7, ja: 8, zh: 5 };
const PACE_OTHER = 14;

const IDLE: ReaderState = { status: 'idle', id: null, sentence: '', index: 0, count: 0, elapsedMs: 0, totalMs: 0, error: null };

/** Elapsed and the guess of the whole: the sentences left at the pace of those spoken, or at the language's pace before any is. */
function timing(parts: readonly string[], index: number, t: { spentMs: number; elapsedMs: number; pace: number }) {
  const { spentMs, elapsedMs, pace } = t;
  const charsFrom = (i: number) => parts.slice(i).reduce((n, p) => n + p.length, 0);
  const doneChars = charsFrom(0) - charsFrom(index);
  const rate = doneChars > 0 && spentMs > 0 ? doneChars / spentMs : pace / 1000;
  return { elapsedMs, totalMs: Math.max(elapsedMs, Math.round(spentMs + charsFrom(index) / rate)) };
}

export function createReader(speaker: Speaker, deps: ReaderDeps): Reader {
  const now = deps.now ?? Date.now;
  const every =
    deps.every ??
    ((f, ms) =>
      (
        (t) => () =>
          clearInterval(t)
      )(setInterval(f, ms)));
  const listeners = new Set<(s: ReaderState) => void>();
  let voices: Promise<VoiceInfo[]> | null = null;
  let run = 0;
  let s: ReaderState = IDLE;
  let parts: string[] = [];
  let voice: { voice: string | null; lang: string } = { voice: null, lang: deps.device };
  let pace = PACE_OTHER;
  let spentMs = 0; // speaking time of the sentences before this one
  let sentenceMs = 0; // speaking time of this sentence before its last resume
  let since: number | null = null; // when this sentence last started or resumed speaking
  let stopTick: (() => void) | null = null;
  let held: number | null = null; // the sentence to go on with at resume, when a pause came between two

  const elapsed = () => spentMs + sentenceMs + (since === null ? 0 : now() - since);
  const view = (): ReaderState => (s.status === 'idle' ? s : { ...s, ...timing(parts, s.index, { spentMs, elapsedMs: elapsed(), pace }) });
  const tell = () => {
    const v = view();
    listeners.forEach((f) => f(v));
  };
  const ticking = (on: boolean) => {
    if (on && !stopTick) stopTick = every(tell, deps.tickMs ?? 250);
    if (!on && stopTick) {
      stopTick();
      stopTick = null;
    }
  };
  const end = (error: string | null) => {
    run++;
    since = null;
    ticking(false);
    s = { ...IDLE, error };
    tell();
  };
  const next = (mine: number, i: number) => {
    if (mine !== run) return;
    if (i >= parts.length) return end(null);
    spentMs += sentenceMs + (since === null ? 0 : now() - since);
    sentenceMs = 0;
    since = s.status === 'paused' ? null : now();
    s = { ...s, sentence: parts[i], index: i };
    tell();
    speaker.say(parts[i], { ...voice, nextText: parts[i + 1] }, (error) => {
      if (mine !== run) return;
      if (error) return end(error);
      // A pause that came while this sentence was ending found the speaker idle: the next waits for resume.
      if (s.status === 'paused') held = i + 1;
      else next(mine, i + 1);
    });
  };

  return {
    async speak(id, markdown) {
      if (s.status !== 'idle') {
        speaker.stop();
        end(null);
      }
      const mine = ++run;
      const text = speakable(markdown);
      const lang = languageOf(text, deps.device);
      voices ??= speaker.voices().catch(() => []);
      const list = await voices;
      if (list.length === 0) voices = null; // asked again next time
      const found = pickVoice(list, lang, deps.device);
      if (mine !== run) return;
      parts = sentences(text);
      if (parts.length === 0) return end(null);
      voice = { voice: found?.id ?? null, lang: found?.lang ?? localeOf(lang, deps.device) };
      pace = PACE[lang] ?? PACE_OTHER;
      spentMs = 0;
      sentenceMs = 0;
      since = null;
      held = null;
      s = { ...IDLE, status: 'speaking', id, count: parts.length };
      ticking(true);
      next(mine, 0);
    },
    pause() {
      if (s.status !== 'speaking') return;
      speaker.pause();
      if (since !== null) sentenceMs += now() - since;
      since = null;
      s = { ...s, status: 'paused' };
      ticking(false);
      tell();
    },
    resume() {
      if (s.status !== 'paused') return;
      s = { ...s, status: 'speaking' };
      ticking(true);
      if (held !== null) {
        const i = held;
        held = null;
        return next(run, i);
      }
      speaker.resume();
      since = now();
      tell();
    },
    stop() {
      run++; // also drops a speak still looking up its voice
      if (s.status === 'idle') return;
      speaker.stop();
      end(null);
    },
    state: view,
    subscribe(f) {
      listeners.add(f);
      return () => void listeners.delete(f);
    },
  };
}
