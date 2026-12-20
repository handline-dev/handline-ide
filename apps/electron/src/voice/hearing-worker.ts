// Voice input's Best engine, an Electron utility process (hearing-app.ts starts it): sherpa-onnx's Node addon runs Qwen3-ASR on the CPU,
// one hold's pieces a request, their words joined. Started with the addon's and the model's folders; the model loads at start.
import path from 'node:path';
import type { HearAnswer, HearAsk } from '#src/voice/hearing.ts';

interface Addon {
  createOfflineRecognizer(config: unknown): unknown;
  createOfflineStream(recognizer: unknown): unknown;
  acceptWaveformOffline(stream: unknown, wave: { sampleRate: number; samples: Float32Array }): void;
  decodeOfflineStream(recognizer: unknown, stream: unknown): void;
  getOfflineStreamResultAsJson(stream: unknown): string;
}

const [addonDir, modelDir] = process.argv.slice(2);
const port = (
  process as unknown as { parentPort: { on(e: 'message', f: (m: { data: HearAsk }) => void): void; postMessage(a: HearAnswer): void } }
).parentPort;
// The addon is CommonJS with its dylibs beside it; required by its own path, so nothing resolves a package by name.
const addon = require(path.join(addonDir, 'sherpa-onnx.node')) as Addon; // eslint-disable-line @typescript-eslint/no-require-imports
const file = (name: string) => path.join(modelDir, name);
const recognizer = addon.createOfflineRecognizer({
  featConfig: { sampleRate: 16000, featureDim: 128 },
  modelConfig: {
    qwen3Asr: {
      convFrontend: file('conv_frontend.onnx'),
      encoder: file('encoder.int8.onnx'),
      decoder: file('decoder.int8.onnx'),
      tokenizer: file('tokenizer'),
    },
    numThreads: 4,
    provider: 'cpu',
    debug: 0,
  },
});

function hear(samples: Float32Array): string {
  const stream = addon.createOfflineStream(recognizer);
  addon.acceptWaveformOffline(stream, { sampleRate: 16000, samples });
  addon.decodeOfflineStream(recognizer, stream);
  return (JSON.parse(addon.getOfflineStreamResultAsJson(stream)) as { text?: string }).text?.trim() ?? '';
}

port.on('message', ({ data: a }) => {
  try {
    port.postMessage({ id: a.id, ok: true, text: a.pieces.map(hear).filter(Boolean).join(' ') });
  } catch (err) {
    port.postMessage({ id: a.id, ok: false, error: err instanceof Error ? err.message : String(err) });
  }
});
