// Voice input's engine on this Mac: Best is Qwen3-ASR 0.6B (sherpa-onnx's int8 build, Apache-2.0) in a worker process, given a hold's
// audio after release; Apple is the helper's system speech, and hears every hold until Best's model is here. The engine picked, and
// whether the person stopped the model's download, are kept per Mac.
import fs from 'node:fs';
import path from 'node:path';
import type { ShellVoiceEvent } from '@handline/app-core/voice';
import type { Model, VoiceModel } from '#src/voice/model.ts';

export type HearingState = Extract<ShellVoiceEvent, { ev: 'hearing' }>['hearing'];
type HearingEngine = HearingState['engine'];

/** sherpa-onnx's export of Qwen3-ASR 0.6B, pinned to the bytes of its asr-models release. */
export const HEARING_MODEL: Model = {
  url: 'https://github.com/k2-fsa/sherpa-onnx/releases/download/asr-models/sherpa-onnx-qwen3-asr-0.6B-int8-2026-03-25.tar.bz2',
  sha256: '393f8a14e2f5fb96746aaab342997a40641001fbd5bf9592a080a8329178ee96',
  bytes: 878_702_423,
  folder: 'sherpa-onnx-qwen3-asr-0.6B-int8-2026-03-25',
  files: [
    'conv_frontend.onnx',
    'encoder.int8.onnx',
    'decoder.int8.onnx',
    'tokenizer/vocab.json',
    'tokenizer/merges.txt',
    'tokenizer/tokenizer_config.json',
  ],
};

export const RATE = 16_000;
/** The model takes about 15 s at once (its 512-token window holds the audio and the words); a longer hold is cut into pieces. */
const PIECE = { min: 5 * RATE, max: 15 * RATE, frame: RATE / 10 };
const ENGINES: readonly HearingEngine[] = ['apple', 'fast', 'best'];
const LANGUAGE_TAG = /^[A-Za-z]{2,3}(?:[-_][A-Za-z0-9]{2,8}){0,3}$/;

export function isLanguageTag(value: unknown): value is string {
  return typeof value === 'string' && LANGUAGE_TAG.test(value);
}

function preferredLanguages(tags: string[]): string[] {
  const seen = new Set<string>();
  return tags.filter((tag) => {
    if (!isLanguageTag(tag)) return false;
    const language = tag.split(/[-_]/, 1)[0].toLowerCase();
    if (seen.has(language)) return false;
    seen.add(language);
    return true;
  });
}

/** A hold's audio in pieces the model takes whole, each cut at the quietest tenth of a second between 5 and 15 s into it. */
export function pieces(samples: Int16Array): Float32Array[] {
  const out: Float32Array[] = [];
  let at = 0;
  while (samples.length - at > PIECE.max) {
    let cut = at + PIECE.max;
    let quietest = Infinity;
    for (let f = at + PIECE.min; f + PIECE.frame <= at + PIECE.max; f += PIECE.frame) {
      let sum = 0;
      for (let i = f; i < f + PIECE.frame; i++) sum += samples[i] * samples[i];
      if (sum < quietest) [quietest, cut] = [sum, f + PIECE.frame / 2];
    }
    const piece = samples.subarray(at, cut);
    out.push(toFloat(piece));
    at = cut;
  }
  const rest = samples.subarray(at);
  if (rest.length) out.push(toFloat(rest));
  return out;
}

const toFloat = (s: Int16Array): Float32Array => Float32Array.from(s, (v) => v / 32768);

/** A worker request: the pieces of one hold, heard in order. */
export interface HearAsk {
  id: number;
  pieces: Float32Array[];
}
export type HearAnswer = { id: number; ok: true; text: string } | { id: number; ok: false; error: string };

export interface HearWorker {
  ask(a: HearAsk): void;
  onAnswer(f: (a: HearAnswer) => void): void;
  onExit(f: () => void): void;
  kill(): void;
}

export interface HearingDeps {
  model: VoiceModel;
  /** The worker and its addon are in this build, for this Mac's architecture. */
  available: boolean;
  prefsFile: string;
  languages(): string[];
  startWorker(modelDir: string): HearWorker;
  changed(s: HearingState): void;
  /** The worker, a gigabyte in memory, ends after this long unused. */
  idleMs?: number;
}

type Kept = Pick<HearingState, 'engine' | 'stopped' | 'language'>;
const DEFAULTS: Kept = { engine: 'best', stopped: false, language: null };
const IDLE_MS = 10 * 60_000;

export function readHearing(file: string): Kept {
  try {
    const p = JSON.parse(fs.readFileSync(file, 'utf8')) as Partial<Kept>;
    return {
      engine: isEngine(p.engine) ? p.engine : DEFAULTS.engine,
      stopped: p.stopped === true,
      language: isLanguageTag(p.language) ? p.language : null,
    };
  } catch {
    return DEFAULTS;
  }
}

export const isEngine = (v: unknown): v is HearingEngine => ENGINES.includes(v as HearingEngine);

export class Hearing {
  private kept: Kept;
  private worker: HearWorker | null = null;
  private waiting = new Map<number, (a: HearAnswer) => void>();
  private asked = 0;
  private idle: NodeJS.Timeout | null = null;
  /** The worker died before it answered once (a damaged model, an addon without it, no memory): holds go to Apple until the model
   *  is downloaded or removed again. */
  private broken = false;
  /** A failed download starts again by itself once per run; after that only the person's download does. */
  private retried = false;
  private d: HearingDeps;

  constructor(d: HearingDeps) {
    this.d = d;
    this.kept = readHearing(d.prefsFile);
    d.model.onChange(() => this.tell());
  }

  state(): HearingState {
    const languages = preferredLanguages(this.d.languages());
    const language = this.kept.language;
    return {
      ...this.kept,
      language: language !== null && languages.includes(language) ? language : null,
      languages,
      available: this.d.available,
      model: this.d.model.state(),
    };
  }

  set(engine: HearingEngine): void {
    this.keep({ engine });
    if (engine !== 'best') this.stopWorker();
  }

  setLanguage(language: unknown): boolean {
    if (language !== null && (typeof language !== 'string' || !preferredLanguages(this.d.languages()).includes(language))) return false;
    this.keep({ language });
    return true;
  }

  /** The person asked for the model: a download they stopped before starts by itself again after this. */
  download(): Promise<void> {
    if (!this.d.available) return Promise.resolve();
    this.broken = false;
    this.keep({ stopped: false });
    return this.d.model.download();
  }

  cancel(): void {
    this.keep({ stopped: true });
    this.d.model.cancel();
  }

  remove(): void {
    this.broken = false;
    this.stopWorker();
    this.keep({ stopped: true });
    this.d.model.remove();
  }

  /** Whether this hold is heard by the model. With Best picked and its model missing, the hold goes to Apple and the download starts
   *  quietly, unless the person stopped it. */
  takesHold(): boolean {
    if (!this.d.available || this.kept.engine !== 'best' || this.broken) return false;
    if (this.d.model.folder()) {
      this.started();
      return true;
    }
    const m = this.d.model.state().state;
    if (this.kept.stopped || (m === 'failed' && this.retried)) return false;
    if (m === 'failed') this.retried = true;
    if (m === 'none' || m === 'failed') void this.d.model.download();
    return false;
  }

  /** The words of one hold's audio; an empty hold answers no words without the model. */
  recognise(samples: Int16Array): Promise<string> {
    if (!samples.length) return Promise.resolve('');
    const worker = this.started();
    if (!worker) return Promise.reject(new Error('the speech model is not downloaded'));
    const id = ++this.asked;
    return new Promise((resolve, reject) => {
      this.waiting.set(id, (a) => (a.ok ? resolve(a.text.trim()) : reject(new Error(a.error))));
      worker.ask({ id, pieces: pieces(samples) });
    });
  }

  stopWorker(): void {
    const w = this.worker;
    this.worker = null;
    if (this.idle) clearTimeout(this.idle);
    this.idle = null;
    w?.kill();
    this.failAll('the speech model stopped');
  }

  /** The worker, started so the model loads while the person speaks; it ends once unused for a while. */
  private started(): HearWorker | null {
    if (this.idle) clearTimeout(this.idle);
    this.idle = setTimeout(() => this.stopWorker(), this.d.idleMs ?? IDLE_MS);
    this.idle.unref();
    if (this.worker) return this.worker;
    const dir = this.d.available ? this.d.model.folder() : null;
    if (!dir) return null;
    const w = this.d.startWorker(dir);
    this.worker = w;
    let answered = false;
    w.onAnswer((a) => {
      answered = true;
      const done = this.worker === w ? this.waiting.get(a.id) : undefined;
      this.waiting.delete(a.id);
      done?.(a);
    });
    w.onExit(() => {
      if (this.worker !== w) return;
      this.worker = null;
      if (!answered) this.broken = true;
      this.failAll('the speech model stopped');
    });
    return w;
  }

  private failAll(error: string): void {
    const all = [...this.waiting];
    this.waiting.clear();
    for (const [id, done] of all) done({ id, ok: false, error });
  }

  private keep(p: Partial<Kept>): void {
    this.kept = { ...this.kept, ...p };
    fs.mkdirSync(path.dirname(this.d.prefsFile), { recursive: true });
    fs.writeFileSync(this.d.prefsFile, JSON.stringify(this.kept));
    this.tell();
  }

  private tell(): void {
    if (this.d.model.state().state !== 'ready') this.stopWorker();
    this.d.changed(this.state());
  }
}
