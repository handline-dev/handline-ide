// The natural voice: Supertonic 3 (model.ts) speaking in a worker process (natural-worker.ts), one sentence at a time as the
// reader gives them, played with macOS's afplay. The voice and speed picked, and whether the first Listen asked, are kept per Mac.
import fs from 'node:fs';
import path from 'node:path';
import type { ShellVoiceEvent } from '@handline/app-core/voice';
import type { VoiceModel } from '#src/voice/model.ts';

type NaturalVoiceState = Extract<ShellVoiceEvent, { ev: 'natural' }>['natural'];
/** In the order of the model's voice styles (sorted by name), so a preset's place is its speaker id. */
type Preset = Exclude<NaturalVoiceState['voice'], 'system'>;
export const PRESETS: readonly Preset[] = ['F1', 'F2', 'F3', 'F4', 'F5', 'M1', 'M2', 'M3', 'M4', 'M5'];
/** The languages the model reads; another is read by the system voice. */
export const NATURAL_LANGS = new Set(
  'en ko ja ar bg cs da de el es et fi fr hi hr hu id it lt lv nl pl pt ro ru sk sl sv tr uk vi'.split(' '),
);
export const SPEED = { min: 0.8, max: 1.5, start: 1.2 } as const;

export type Prefs = Pick<NaturalVoiceState, 'voice' | 'speed' | 'asked'>;
/** The model's licence a download agrees to; a newer one asks again. */
export const LICENCE = 'BigScience Open RAIL-M 2022-08-18';
/** The licence agreed to on this Mac, and when. */
type Kept = Prefs & { agreed: { licence: string; at: string } | null };
export type NaturalState = NaturalVoiceState;

/** A worker request: speak `text` into the wave file `out`. */
export interface Ask {
  id: number;
  text: string;
  sid: number;
  speed: number;
  lang: string;
  out: string;
}
export type Answer = { id: number; ok: true } | { id: number; ok: false; error: string };

export interface Worker {
  ask(a: Ask): void;
  onAnswer(f: (a: Answer) => void): void;
  onExit(f: () => void): void;
  kill(): void;
}
export interface Player {
  pause(): void;
  resume(): void;
  stop(): void;
  /** Resolves when the sound ends or is stopped; rejects when it cannot play. */
  done: Promise<void>;
}

export interface NaturalDeps {
  model: VoiceModel;
  /** The worker and its addon are in this build, for this Mac's architecture. */
  available: boolean;
  prefsFile: string;
  /** Where the spoken sentences are written, each deleted once played. */
  tmp: string;
  startWorker(modelDir: string): Worker;
  play(file: string): Player;
  changed(s: NaturalState): void;
}

const DEFAULTS: Kept = { voice: 'system', speed: SPEED.start, asked: false, agreed: null };

export function readPrefs(file: string): Kept {
  try {
    const p = JSON.parse(fs.readFileSync(file, 'utf8')) as Partial<Kept>;
    return {
      voice: p.voice === 'system' || PRESETS.includes(p.voice as Preset) ? (p.voice as Prefs['voice']) : DEFAULTS.voice,
      speed: isSpeed(p.speed) ? p.speed : DEFAULTS.speed,
      asked: p.asked === true,
      agreed:
        typeof p.agreed?.licence === 'string' && typeof p.agreed.at === 'string' ? { licence: p.agreed.licence, at: p.agreed.at } : null,
    };
  } catch {
    return DEFAULTS;
  }
}

export const isSpeed = (v: unknown): v is number => typeof v === 'number' && v >= SPEED.min && v <= SPEED.max;

interface Prepared {
  request: Ask;
  answer: Answer | null;
}

interface Saying {
  prepared: Prepared;
  nextText?: string;
  done: (error?: string) => void;
  player: Player | null;
}

export class NaturalVoice {
  private prefs: Kept;
  private worker: Worker | null = null;
  private now: Saying | null = null;
  private next: Prepared | null = null;
  private paused = false;
  /** Each sentence's own id: the reader's numbers start over with each page. */
  private asked = 0;
  private d: NaturalDeps;

  constructor(d: NaturalDeps) {
    this.d = d;
    this.prefs = readPrefs(d.prefsFile);
    d.model.onChange(() => this.tell());
  }

  state(): NaturalState {
    const { agreed, ...prefs } = this.prefs;
    return { ...prefs, agreed: agreed?.licence === LICENCE, available: this.d.available, model: this.d.model.state() };
  }

  set(p: Partial<Kept>): void {
    const voiceChanged = p.voice !== undefined && p.voice !== this.prefs.voice;
    if (voiceChanged || (p.speed !== undefined && p.speed !== this.prefs.speed)) this.dropNext();
    this.prefs = { ...this.prefs, ...p };
    fs.mkdirSync(path.dirname(this.d.prefsFile), { recursive: true });
    fs.writeFileSync(this.d.prefsFile, JSON.stringify(this.prefs));
    if (voiceChanged && this.prefs.voice === 'system') this.stopWorker();
    this.tell();
  }

  /** The person agreed to the licence by asking for the download. */
  download(): Promise<void> {
    if (!this.d.available) return Promise.resolve();
    this.set({ agreed: { licence: LICENCE, at: new Date().toISOString() } });
    return this.d.model.download();
  }

  cancel(): void {
    this.d.model.cancel();
  }

  /** Deletes this Mac's model; what it read with goes to the system voice. */
  remove(): void {
    this.hush();
    this.stopWorker();
    this.d.model.remove();
  }

  /** Whether a text in `lang` (a tag such as ko-KR) is read by the natural voice now. */
  handles(lang: string): boolean {
    const ready = this.d.available && this.d.model.folder() !== null;
    return ready && this.prefs.voice !== 'system' && NATURAL_LANGS.has(lang.slice(0, 2).toLowerCase());
  }

  /** Speaks one sentence, preparing the next as it plays. Only a later say can play the prepared sentence. */
  say({ text, lang, nextText }: { text: string; lang: string; nextText?: string }, done: (error?: string) => void): void {
    if (this.now) this.hush();
    this.paused = false;
    const language = lang.slice(0, 2).toLowerCase();
    const prepared = this.next;
    if (prepared?.request.text === text && prepared.request.lang === language) {
      this.next = null;
      this.now = { prepared, nextText, done, player: null };
      this.playReady(this.now);
      return;
    }
    this.dropNext();
    const worker = this.started();
    if (!worker) return done('natural voice not downloaded');
    fs.mkdirSync(this.d.tmp, { recursive: true });
    const fresh = this.prepare(text, language);
    this.now = { prepared: fresh, nextText, done, player: null };
    worker.ask(fresh.request);
  }

  private prepare(text: string, lang: string): Prepared {
    const id = ++this.asked;
    const sid = PRESETS.indexOf(this.prefs.voice as Preset);
    const out = path.join(this.d.tmp, `say-${id}.wav`);
    return { request: { id, text, sid, speed: this.prefs.speed, lang, out }, answer: null };
  }

  pause(): void {
    this.paused = true;
    this.now?.player?.pause();
  }

  resume(): void {
    this.paused = false;
    this.now?.player?.resume();
  }

  /** Stops what is spoken, telling nothing. */
  hush(): void {
    const s = this.now;
    this.now = null;
    this.paused = false;
    this.dropNext();
    if (!s) return;
    s.player?.stop();
    this.dropFile(s.prepared.request.id);
  }

  private dropNext(): void {
    if (this.next) this.dropFile(this.next.request.id);
    this.next = null;
  }

  private dropFile(id: number): void {
    fs.rm(path.join(this.d.tmp, `say-${id}.wav`), { force: true }, () => undefined);
  }

  /** The worker ends with the app or a removed model; a sentence still spoken is told it stopped. */
  stopWorker(): void {
    const w = this.worker;
    this.worker = null;
    w?.kill();
    const s = this.now;
    this.hush();
    s?.done('the natural voice stopped');
  }

  private started(): Worker | null {
    if (this.worker) return this.worker;
    const dir = this.d.available ? this.d.model.folder() : null;
    if (!dir) return null;
    const w = this.d.startWorker(dir);
    this.worker = w;
    w.onAnswer((a) => {
      if (this.worker === w) this.answered(a);
      else this.dropFile(a.id);
    });
    w.onExit(() => {
      if (this.worker !== w) return;
      this.worker = null;
      const s = this.now;
      if (s?.player) return this.dropNext();
      this.hush();
      s?.done('the natural voice stopped');
    });
    return w;
  }

  private answered(a: Answer): void {
    if (this.next?.request.id === a.id) {
      this.next.answer = a;
      return;
    }
    const s = this.now;
    if (!s || s.prepared.request.id !== a.id) return this.dropFile(a.id);
    s.prepared.answer = a;
    this.playReady(s);
  }

  private playReady(s: Saying): void {
    const { request, answer } = s.prepared;
    if (!answer) return;
    if (!answer.ok) return this.ended(s, answer.error);
    const player = this.d.play(request.out);
    s.player = player;
    if (this.paused) player.pause();
    player.done.then(
      () => this.ended(s),
      (err: unknown) => this.ended(s, err instanceof Error ? err.message : String(err)),
    );
    if (s.nextText && this.worker) {
      this.next = this.prepare(s.nextText, request.lang);
      this.worker.ask(this.next.request);
    }
  }

  private ended(s: Saying, error?: string): void {
    this.dropFile(s.prepared.request.id);
    if (this.now !== s) return;
    this.now = null;
    if (error !== undefined) this.dropNext();
    s.done(error);
  }

  private tell(): void {
    if (this.d.model.state().state !== 'ready') this.stopWorker();
    this.d.changed(this.state());
  }
}
