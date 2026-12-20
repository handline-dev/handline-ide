// Push-to-talk: hold to speak, release to keep the words. The platform's listener (the Mac app's voice helper or its own model, the
// phone's voice module) hears on the device; this keeps the words, the level the waveform draws, and how the hold ended.
import type { Reader } from '#src/voice-reader.ts';
import { languageOf, localeOf } from '#src/voice-text.ts';

export type Refused = 'microphone' | 'speech';

/** What the platform's listener tells, in order. A `final` is appended to the words before it; a `partial` replaces the last one. */
export type Heard =
  | { ev: 'started' }
  | { ev: 'partial'; text: string }
  | { ev: 'final'; text: string }
  | { ev: 'level'; db: number }
  /** The hold's audio is being turned into words after release (a model that does not hear live): the words come, then ended. */
  | { ev: 'recognising' }
  | { ev: 'ended'; reason: 'stopped' | 'cancelled' | 'limit' }
  | { ev: 'denied'; what: Refused }
  | { ev: 'failed'; message: string };

/** The platform's side. `cancel` always ends with an `ended` of reason cancelled, even when nothing was heard. */
export interface Listener {
  /** `lang` is what a listener that takes one language hears in; a model that finds the language itself ignores it. */
  listen(lang: string): void;
  stop(): void;
  cancel(): void;
  on(f: (e: Heard) => void): () => void;
  /** Opens the system's settings where the person gives back what they refused. */
  openSettings(what: Refused): void;
}

export interface DictationState {
  status: 'idle' | 'starting' | 'listening' | 'finishing';
  /** The words so far, the unsettled ones at the end. */
  text: string;
  /** The loudness for the waveform, 0 to 1. */
  level: number;
  /** Why the last hold ended: limit is the system's own time cap, the words kept. */
  ended: 'stopped' | 'cancelled' | 'limit' | null;
  /** Set when the person refused it: the screen offers Settings. */
  denied: Refused | null;
  error: string | null;
}

export interface Dictation {
  start(): void;
  /** What the person wrote last: its letters choose the language a one-language listener hears in. */
  note(written: string): void;
  /** Ends the hold and answers its words, once the last of them are settled. */
  stop(): Promise<string>;
  cancel(): void;
  openSettings(): void;
  state(): DictationState;
  subscribe(f: (s: DictationState) => void): () => void;
}

export interface DictationDeps {
  /** The device's language, e.g. ko-KR: what is listened for, unless what the person wrote last is in another script. */
  device: string;
  /** The app's reader, stopped when a hold starts so the microphone does not hear it. */
  reader?: Pick<Reader, 'stop'>;
  /** How long a stop waits for the last words before it answers with what it has. */
  finishMs?: number;
  /** How long it waits once the listener says it is turning the audio into words. */
  recogniseMs?: number;
  wait?: (f: () => void, ms: number) => () => void;
}

const FLOOR_DB = -55;
const SPAN_DB = 45;

/** The waveform's level from a loudness in dB: it rises at once and falls back gently. */
export function levelOf(db: number, before: number): number {
  const now = Math.min(1, Math.max(0, (db - FLOOR_DB) / SPAN_DB));
  return now >= before ? now : before * 0.6 + now * 0.4;
}

/** Settled words and the unsettled tail as one text. */
export function joinHeard(settled: readonly string[], partial: string): string {
  return [...settled, partial].join(' ').replace(/\s+/g, ' ').trim();
}

const IDLE: DictationState = { status: 'idle', text: '', level: 0, ended: null, denied: null, error: null };

export function createDictation(listener: Listener, deps: DictationDeps): Dictation {
  const wait =
    deps.wait ??
    ((f, ms) =>
      (
        (t) => () =>
          clearTimeout(t)
      )(setTimeout(f, ms)));
  const listeners = new Set<(s: DictationState) => void>();
  let s: DictationState = IDLE;
  let settled: string[] = [];
  let partial = '';
  let stopWanted = false;
  let cancels = 0; // cancels sent whose ended has not come back
  let written = '';
  const finished: ((text: string) => void)[] = [];
  let giveUp: (() => void) | null = null;

  const set = (next: Partial<DictationState>) => {
    s = { ...s, ...next };
    listeners.forEach((f) => f(s));
  };
  const close = (next: Partial<DictationState>) => {
    giveUp?.();
    giveUp = null;
    stopWanted = false;
    set({ status: 'idle', level: 0, ...next });
    const text = s.text;
    finished.splice(0).forEach((f) => f(text));
  };

  listener.on((e) => {
    if (e.ev === 'ended' && e.reason === 'cancelled' && cancels > 0) {
      cancels--;
      return;
    }
    if (s.status === 'idle') return;
    switch (e.ev) {
      case 'started':
        if (stopWanted) {
          set({ status: 'finishing' });
          listener.stop();
        } else set({ status: 'listening' });
        return;
      case 'partial':
        partial = e.text;
        return set({ text: joinHeard(settled, partial) });
      case 'final':
        settled.push(e.text);
        partial = '';
        return set({ text: joinHeard(settled, partial) });
      case 'level':
        return set({ level: levelOf(e.db, s.level) });
      case 'recognising':
        giveUp?.();
        giveUp = wait(timedOut, deps.recogniseMs ?? 5 * 60_000);
        return set({ status: 'finishing', level: 0 });
      case 'ended':
        return close({ ended: e.reason });
      case 'denied':
        return close({ denied: e.what });
      case 'failed':
        return close({ error: e.message });
    }
  });

  const cancelNative = () => {
    cancels++;
    listener.cancel();
  };
  const timedOut = () => {
    giveUp = null;
    cancelNative();
    close({ ended: 'stopped' });
  };

  return {
    start() {
      if (s.status !== 'idle') cancelNative();
      giveUp?.();
      giveUp = null;
      const before = s.text;
      finished.splice(0).forEach((f) => f(before)); // a stop still finishing answers its own words
      deps.reader?.stop();
      settled = [];
      partial = '';
      stopWanted = false;
      set({ ...IDLE, status: 'starting' });
      const lang = languageOf(written, deps.device);
      listener.listen(lang === deps.device.split(/[-_]/)[0].toLowerCase() ? deps.device : localeOf(lang, deps.device));
    },
    note(text) {
      if (text.trim()) written = text;
    },
    stop() {
      if (s.status === 'idle') return Promise.resolve(s.text);
      const done = new Promise<string>((resolve) => finished.push(resolve));
      if (s.status === 'starting') stopWanted = true;
      else if (s.status === 'listening') {
        set({ status: 'finishing' });
        listener.stop();
      }
      giveUp ??= wait(timedOut, deps.finishMs ?? 3000);
      return done;
    },
    cancel() {
      if (s.status === 'idle') return;
      cancelNative();
      settled = [];
      partial = '';
      close({ text: '', ended: 'cancelled' });
    },
    openSettings() {
      if (s.denied) listener.openSettings(s.denied);
    },
    state: () => s,
    subscribe(f) {
      listeners.add(f);
      return () => void listeners.delete(f);
    },
  };
}
