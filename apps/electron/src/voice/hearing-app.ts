// Voice input's Best engine wired to Electron: its model downloaded like the natural voice's, its worker a utility process, kept under
// the app's data folder.
import fs from 'node:fs';
import path from 'node:path';
import type { HearingState } from '#src/voice/hearing.ts';
import { app, utilityProcess } from 'electron';
import { HEARING_MODEL, Hearing, type HearAnswer, type HearWorker } from '#src/voice/hearing.ts';
import { VoiceModel } from '#src/voice/model.ts';
import { addonDir, extract, get, throttled } from '#src/voice/natural-app.ts';

function worker(script: string, addon: string, modelDir: string): HearWorker {
  const p = utilityProcess.fork(script, [addon, modelDir], { serviceName: 'Handline Hearing', stdio: 'ignore' });
  return {
    ask: (a) => p.postMessage(a),
    onAnswer: (f) => p.on('message', (m: HearAnswer) => f(m)),
    onExit: (f) => p.on('exit', () => f()),
    kill: () => void p.kill(),
  };
}

export function hearing(languages: () => string[], changed: (s: HearingState) => void): Hearing {
  const data = path.join(app.getPath('userData'), 'voice');
  const addon = addonDir();
  const script = path.join(import.meta.dirname, 'hearing-worker.cjs');
  return new Hearing({
    model: new VoiceModel({ dir: path.join(data, 'hearing-model'), get, extract, model: HEARING_MODEL }),
    available: !!addon && fs.existsSync(script),
    prefsFile: path.join(data, 'hearing.json'),
    languages,
    startWorker: (dir) => worker(script, addon!, dir),
    changed: throttled(changed),
  });
}
