// The Mac app's one reader and one dictation (app-core voice), made once on window.handline.voice; none in a plain browser.
import { voiceOfShell, type DictationState, type ReaderState, type ShellVoiceEvent, type Voice } from '@handline/app-core/voice';
import { useSyncExternalStore } from 'react';
import { takeSound } from '#src/chat/sound.ts';
import { shell } from '#src/shell.ts';

let made: Voice | null = null;
let asked = false;
const waiting = new Set<() => void>();

function ask() {
  if (asked) return;
  asked = true;
  const v = shell()?.voice;
  if (!v) return;
  void voiceOfShell(v).then((voice) => {
    made = voice;
    waiting.forEach((f) => f());
  });
}

const onMade = (f: () => void) => {
  ask();
  waiting.add(f);
  return () => void waiting.delete(f);
};

export const useVoice = (): Voice | null => useSyncExternalStore(onMade, () => made);

const IDLE_READER: ReaderState = { status: 'idle', id: null, sentence: '', index: 0, count: 0, elapsedMs: 0, totalMs: 0, error: null };
const IDLE_DICTATION: DictationState = { status: 'idle', text: '', level: 0, ended: null, denied: null, error: null };

/** Subscribes `f` to the voice's part through `on`, once the voice is made. */
function follow(on: (v: Voice, f: () => void) => () => void) {
  return (f: () => void) => {
    let stop: (() => void) | undefined = made ? on(made, f) : undefined;
    const off = onMade(() => {
      stop ??= made ? on(made, f) : undefined;
      f();
    });
    return () => {
      off();
      stop?.();
    };
  };
}

// The reader's view is a new object on each call: the last one told is kept so the snapshot stays the same between ticks.
let reading: ReaderState & { line?: Element | null } = IDLE_READER;
const onReader = follow((v, f) =>
  v.reader.subscribe((s) => {
    reading = { ...s, line: current?.line ?? null };
    if (current && s.id === current.id && s.index === 0 && s.sentence) current.first = s.sentence;
    f();
  }),
);
export const useReading = (): ReaderState & { line?: Element | null } => useSyncExternalStore(onReader, () => reading);

const onDictation = follow((v, f) => v.dictation.subscribe(f));
export const useDictation = (): DictationState => useSyncExternalStore(onDictation, () => made?.dictation.state() ?? IDLE_DICTATION);

/** m:ss, for the reading row and the hold's timer. */
export const clock = (ms: number) => {
  const s = Math.floor(ms / 1000);
  return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`;
};

/** What is being read: who wrote it, its first sentence for the row, and the line on screen it is in, where the spoken sentence is marked. */
export interface Reading {
  id: string;
  who: string;
  first: string;
  line: Element | null;
}

let current: Reading | null = null;

/** Reads `text` aloud, stopping whatever was being read. */
export function listen(voice: Voice, r: Omit<Reading, 'first'>, text: string) {
  current = { ...r, first: '' };
  takeSound(null);
  void voice.reader.speak(r.id, text);
}

/** The natural voice as the Mac tells it: the voice picked, speed, licence, model; null in a plain browser or before the first answer. */
export type Natural = Extract<ShellVoiceEvent, { ev: 'natural' }>['natural'];
let natural: Natural | null = null;
const onNatural = (f: () => void) => {
  const v = shell()?.voice;
  if (!v) return () => {};
  if (!natural)
    void v.natural().then((r) => {
      if (!r.ok) return;
      natural = r.natural;
      f();
    });
  return v.onEvent((e) => {
    if (e.ev !== 'natural') return;
    natural = e.natural;
    f();
  });
};
export const useNatural = (): Natural | null => useSyncExternalStore(onNatural, () => natural);
