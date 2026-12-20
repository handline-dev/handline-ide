// The natural voice wired to Electron: the model downloaded with fetch and unpacked with tar, the worker as a utility process, each
// sentence played with afplay (paused and resumed with SIGSTOP and SIGCONT), kept under the app's data folder.
import { execFile, spawn } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import { Readable } from 'node:stream';
import type { ReadableStream } from 'node:stream/web';
import { app, utilityProcess } from 'electron';
import { VoiceModel, type Got } from '#src/voice/model.ts';
import { NaturalVoice, type Answer, type NaturalState, type Player, type Worker } from '#src/voice/natural.ts';

/** sherpa-onnx's addon and its dylibs: the bundle's (package.ts copies them), or the checkout's package. Apple silicon only. */
export function addonDir(): string | null {
  if (process.platform !== 'darwin' || process.arch !== 'arm64') return null;
  const dirs = app.isPackaged
    ? [path.join(process.resourcesPath, 'bin', 'sherpa')]
    : ['..', '../../..'].map((up) => path.join(import.meta.dirname, up, 'node_modules', 'sherpa-onnx-darwin-arm64'));
  return dirs.find((dir) => fs.existsSync(path.join(dir, 'sherpa-onnx.node'))) ?? null;
}

export async function get(url: string, from: number, signal: AbortSignal): Promise<Got> {
  const r = await fetch(url, { headers: from > 0 ? { Range: `bytes=${from}-` } : {}, signal, redirect: 'follow' });
  const range = /^bytes (?<start>\d+)-/.exec(r.headers.get('content-range') ?? '')?.groups?.start;
  if (!r.body) throw new Error(`the download answered ${r.status} with no body`);
  return { status: r.status, start: range ? Number(range) : null, body: Readable.fromWeb(r.body as ReadableStream<Uint8Array>) };
}

export const extract = (archive: string, into: string) =>
  new Promise<void>((resolve, reject) =>
    execFile('/usr/bin/tar', ['-xjf', archive, '-C', into], (err) =>
      err ? reject(new Error(`unpacking failed: ${err.message}`)) : resolve(),
    ),
  );

function worker(script: string, addon: string, modelDir: string): Worker {
  const p = utilityProcess.fork(script, [addon, modelDir], { serviceName: 'Handline Voice', stdio: 'ignore' });
  return {
    ask: (a) => p.postMessage(a),
    onAnswer: (f) => p.on('message', (m: Answer) => f(m)),
    onExit: (f) => p.on('exit', () => f()),
    kill: () => void p.kill(),
  };
}

function play(file: string): Player {
  const p = spawn('/usr/bin/afplay', [file], { stdio: 'ignore' });
  const done = new Promise<void>((resolve, reject) => {
    p.on('error', reject);
    p.on('exit', (code, signal) =>
      code === 0 || signal === 'SIGTERM' ? resolve() : reject(new Error(`afplay ended with ${code ?? signal}`)),
    );
  });
  return {
    pause: () => void p.kill('SIGSTOP'),
    resume: () => void p.kill('SIGCONT'),
    stop: () => {
      p.kill('SIGCONT');
      p.kill('SIGTERM');
    },
    done,
  };
}

/** `changed` as each state comes, but at most every quarter second while a download counts bytes. */
export function throttled<S extends { model: { state: string } }>(changed: (s: S) => void): (s: S) => void {
  let last = 0;
  let timer: NodeJS.Timeout | null = null;
  let latest: S | null = null;
  return (s) => {
    latest = s;
    const wait = 250 - (Date.now() - last);
    if (s.model.state !== 'downloading' || wait <= 0) {
      if (timer) clearTimeout(timer);
      timer = null;
      last = Date.now();
      return changed(s);
    }
    timer ??= setTimeout(() => {
      timer = null;
      last = Date.now();
      if (latest) changed(latest);
    }, wait);
  };
}

/** The natural voice of this Mac; `changed` hears its state, at most every quarter second while a download counts bytes. */
export function naturalVoice(changed: (s: NaturalState) => void): NaturalVoice {
  const data = path.join(app.getPath('userData'), 'voice');
  const addon = addonDir();
  const script = path.join(import.meta.dirname, 'voice-worker.cjs');
  const tell = throttled(changed);
  return new NaturalVoice({
    model: new VoiceModel({ dir: path.join(data, 'model'), get, extract }),
    available: !!addon && fs.existsSync(script),
    prefsFile: path.join(data, 'natural.json'),
    tmp: path.join(app.getPath('temp'), 'handline-voice'),
    startWorker: (dir) => worker(script, addon!, dir),
    play,
    changed: tell,
  });
}
