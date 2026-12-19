// The natural voice's worker, an Electron utility process (natural-app.ts starts it): sherpa-onnx's Node addon runs Supertonic 3 on
// the CPU, one sentence a request, written as a wave file the main process plays. Started with the addon's and the model's folders.
import path from 'node:path';
import type { Answer, Ask } from '#src/voice/natural.ts';

interface Addon {
  createOfflineTts(config: unknown): unknown;
  offlineTtsGenerateWithConfig(tts: unknown, request: unknown): { samples: Float32Array; sampleRate: number };
  writeWave(file: string, wave: { samples: Float32Array; sampleRate: number }): boolean;
}

/** The steps each sentence takes through the model: its default, which the vendor's speed figures use. */
const STEPS = 8;

const [addonDir, modelDir] = process.argv.slice(2);
const port = (process as unknown as { parentPort: { on(e: 'message', f: (m: { data: Ask }) => void): void; postMessage(a: Answer): void } })
  .parentPort;
// The addon is CommonJS with its dylibs beside it; required by its own path, so nothing resolves a package by name.
const addon = require(path.join(addonDir, 'sherpa-onnx.node')) as Addon; // eslint-disable-line @typescript-eslint/no-require-imports
const file = (name: string) => path.join(modelDir, name);
const tts = addon.createOfflineTts({
  model: {
    supertonic: {
      durationPredictor: file('duration_predictor.int8.onnx'),
      textEncoder: file('text_encoder.int8.onnx'),
      vectorEstimator: file('vector_estimator.int8.onnx'),
      vocoder: file('vocoder.int8.onnx'),
      ttsJson: file('tts.json'),
      unicodeIndexer: file('unicode_indexer.bin'),
      voiceStyle: file('voice.bin'),
    },
    numThreads: 4,
    provider: 'cpu',
  },
});

port.on('message', ({ data: a }) => {
  try {
    const wave = addon.offlineTtsGenerateWithConfig(tts, {
      text: a.text,
      sid: a.sid,
      speed: a.speed,
      // Electron's V8 refuses a buffer that points into the addon's memory: the samples are copied.
      enableExternalBuffer: false,
      generationConfig: { sid: a.sid, speed: a.speed, numSteps: STEPS, extra: { lang: a.lang } },
    });
    if (!wave.samples.length) return port.postMessage({ id: a.id, ok: false, error: `no natural voice for ${a.lang}` });
    if (!addon.writeWave(a.out, wave)) return port.postMessage({ id: a.id, ok: false, error: 'the spoken sentence was not written' });
    port.postMessage({ id: a.id, ok: true });
  } catch (err) {
    port.postMessage({ id: a.id, ok: false, error: err instanceof Error ? err.message : String(err) });
  }
});
