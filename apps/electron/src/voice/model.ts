// The natural voice's model on this Mac: downloaded on demand from a pinned address, resumed from where a download stopped, checked
// against its pinned sha256 before it is unpacked, and removed on request. Each Mac keeps its own copy under the app's data folder.
import { createHash } from 'node:crypto';
import fs from 'node:fs';
import path from 'node:path';
import { pipeline } from 'node:stream/promises';

/** The Supertonic 3 int8 build of sherpa-onnx's TTS models release. The upstream model repository is archived, so its bytes are pinned. */
export const MODEL = {
  url: 'https://github.com/k2-fsa/sherpa-onnx/releases/download/tts-models/sherpa-onnx-supertonic-3-tts-int8-2026-05-11.tar.bz2',
  sha256: '82fa96f91c4ef8abaae3a14a3f4153facf88bed821d1f7331cec2700f432c427',
  bytes: 128_774_318,
  folder: 'sherpa-onnx-supertonic-3-tts-int8-2026-05-11',
  files: [
    'duration_predictor.int8.onnx',
    'text_encoder.int8.onnx',
    'vector_estimator.int8.onnx',
    'vocoder.int8.onnx',
    'tts.json',
    'unicode_indexer.bin',
    'voice.bin',
  ],
} as const;
export type Model = { url: string; sha256: string; bytes: number; folder: string; files: readonly string[] };

export type ModelState =
  { state: 'none' } | { state: 'downloading'; got: number; total: number } | { state: 'ready' } | { state: 'failed'; message: string };

/** One answer to a GET from byte `from`: its status, the first byte of a 206 (Content-Range), and the body. */
export interface Got {
  status: number;
  start: number | null;
  body: AsyncIterable<Uint8Array>;
}

export interface ModelDeps {
  /** The folder the model is kept in. */
  dir: string;
  get(url: string, from: number, signal: AbortSignal): Promise<Got>;
  /** Unpacks a .tar.bz2 into a folder. */
  extract(archive: string, into: string): Promise<void>;
  /** A download that receives nothing for this long fails. */
  stallMs?: number;
  /** MODEL, unless a test gives another. */
  model?: Model;
}

const STALL_MS = 60_000;

class Stopped extends Error {}
class Stalled extends Error {}

export class VoiceModel {
  private s: ModelState;
  private listeners = new Set<(s: ModelState) => void>();
  private running: AbortController | null = null;
  private job: Promise<void> = Promise.resolve();
  private d: ModelDeps;
  private m: Model;

  constructor(d: ModelDeps) {
    this.d = d;
    this.m = d.model ?? MODEL;
    this.s = this.isReady() ? { state: 'ready' } : { state: 'none' };
  }

  state(): ModelState {
    return this.s;
  }

  onChange(f: (s: ModelState) => void): () => void {
    this.listeners.add(f);
    return () => void this.listeners.delete(f);
  }

  /** The unpacked model's folder, once it is ready. */
  folder(): string | null {
    return this.s.state === 'ready' ? path.join(this.d.dir, this.m.folder) : null;
  }

  /** Downloads, checks and unpacks the model; a second call while one runs joins nothing and returns at once. */
  async download(): Promise<void> {
    if (this.running?.signal.aborted) await this.job;
    if (this.running || this.s.state === 'ready') return;
    const stop = new AbortController();
    this.running = stop;
    this.job = this.run(stop);
    return this.job;
  }

  private async run(stop: AbortController): Promise<void> {
    try {
      fs.mkdirSync(this.d.dir, { recursive: true });
      const archive = await this.fetch(stop);
      await this.check(archive, stop.signal);
      await this.unpack(archive, stop.signal);
      fs.rmSync(archive, { force: true });
      this.set({ state: 'ready' });
    } catch (err) {
      if (err instanceof Stopped || (stop.signal.aborted && !(err instanceof Stalled))) this.set({ state: 'none' });
      else this.set({ state: 'failed', message: err instanceof Error ? err.message : String(err) });
    } finally {
      if (this.running === stop) this.running = null;
    }
  }

  /** Stops a download; what it received stays, so the next one resumes. */
  cancel(): void {
    this.running?.abort();
  }

  /** Stops a download and deletes the model and any part of it. */
  remove(): void {
    this.cancel();
    fs.rmSync(this.d.dir, { recursive: true, force: true });
    this.set({ state: 'none' });
  }

  private partial(): string {
    return path.join(this.d.dir, 'model.tar.bz2.partial');
  }

  private isReady(): boolean {
    return this.m.files.every((f) => fs.existsSync(path.join(this.d.dir, this.m.folder, f)));
  }

  /** The archive whole in its .partial file: from where the last download stopped, from the start when the server ignores the range. */
  private async fetch(stop: AbortController): Promise<string> {
    const file = this.partial();
    let got = fs.existsSync(file) ? fs.statSync(file).size : 0;
    if (got > this.m.bytes) got = 0;
    if (got === this.m.bytes) return file;
    this.set({ state: 'downloading', got, total: this.m.bytes });
    let stalled = false;
    let timer: NodeJS.Timeout | undefined;
    const quiet = () => {
      clearTimeout(timer);
      timer = setTimeout(() => {
        stalled = true;
        stop.abort();
      }, this.d.stallMs ?? STALL_MS);
    };
    try {
      quiet();
      const r = await this.d.get(this.m.url, got, stop.signal);
      if (r.status === 200) got = 0;
      else if (r.status !== 206 || r.start !== got) {
        await r.body[Symbol.asyncIterator]().return?.();
        throw new Error(`the download answered ${r.status}`);
      }
      const total = this.m.bytes;
      const counted = async function* (set: (s: ModelState) => void) {
        for await (const chunk of r.body) {
          quiet();
          yield chunk;
          got += chunk.length;
          set({ state: 'downloading', got, total });
        }
      };
      await pipeline(
        counted((s) => this.set(s)),
        fs.createWriteStream(file, { flags: got === 0 ? 'w' : 'a' }),
      );
    } catch (err) {
      if (stalled) throw new Stalled('the download stalled', { cause: err });
      if (stop.signal.aborted) throw new Stopped();
      throw err;
    } finally {
      clearTimeout(timer);
    }
    if (got !== this.m.bytes) throw new Error(`the download ended at ${got} of ${this.m.bytes} bytes`);
    return file;
  }

  /** A file that is not the pinned one is deleted, so the next try starts over. */
  private async check(archive: string, signal: AbortSignal): Promise<void> {
    const hash = createHash('sha256');
    for await (const chunk of fs.createReadStream(archive)) {
      if (signal.aborted) throw new Stopped();
      hash.update(chunk as Buffer);
    }
    if (hash.digest('hex') === this.m.sha256) return;
    fs.rmSync(archive, { force: true });
    throw new Error('the download did not match its checksum');
  }

  private async unpack(archive: string, signal: AbortSignal): Promise<void> {
    const into = path.join(this.d.dir, 'unpacking');
    fs.rmSync(into, { recursive: true, force: true });
    fs.mkdirSync(into, { recursive: true });
    await this.d.extract(archive, into);
    if (signal.aborted) {
      fs.rmSync(into, { recursive: true, force: true });
      throw new Stopped();
    }
    const made = path.join(into, this.m.folder);
    if (!this.m.files.every((f) => fs.existsSync(path.join(made, f)))) throw new Error('the model archive is missing files');
    fs.rmSync(path.join(this.d.dir, this.m.folder), { recursive: true, force: true });
    fs.renameSync(made, path.join(this.d.dir, this.m.folder));
    fs.rmSync(into, { recursive: true, force: true });
  }

  private set(s: ModelState): void {
    this.s = s;
    this.listeners.forEach((f) => f(s));
  }
}
