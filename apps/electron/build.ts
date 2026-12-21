// Bundles the main process to dist/main.cjs and the preload to dist/preload.cjs: Electron runs CommonJS, and our packages are TypeScript source.
import { execFileSync } from 'node:child_process';
import fs from 'node:fs';
import process from 'node:process';
import { build, type BuildOptions } from 'esbuild';

const common: BuildOptions = {
  bundle: true,
  platform: 'node',
  format: 'cjs',
  target: 'node22',
  external: ['electron'],
  logLevel: 'info',
  define: { 'import.meta.dirname': '__dirname', 'import.meta.filename': '__filename' },
};

await build({ ...common, entryPoints: ['src/main.ts'], outfile: 'dist/main.cjs' });
await build({ ...common, entryPoints: ['src/preload.ts'], outfile: 'dist/preload.cjs' });
// What a web tab's page carries for its dropdowns.
await build({ ...common, entryPoints: ['src/web-paint/select-preload.ts'], outfile: 'dist/select-preload.cjs' });
// The natural voice's worker, run as a utility process (src/voice/natural-app.ts).
await build({ ...common, entryPoints: ['src/voice/natural-worker.ts'], outfile: 'dist/voice-worker.cjs' });
await build({ ...common, entryPoints: ['src/voice/hearing-worker.ts'], outfile: 'dist/hearing-worker.cjs' });

// The build id the app and the daemon are compared by: the 12-char git sha of the checkout (src/build-id.ts reads it).
let sha = 'unknown';
try {
  sha = execFileSync('git', ['rev-parse', '--short=12', 'HEAD'], { encoding: 'utf8' }).trim();
} catch {
  /* not a git checkout: the build has no id, and no mismatch is told */
}
fs.writeFileSync('dist/build.json', JSON.stringify({ sha }) + '\n');

// The speech helper a checkout's app runs (src/voice/app.ts); the installed app carries its own (package.ts). Built again only when its
// sources changed; a Mac without the Swift compiler runs without speech.
if (process.platform === 'darwin') {
  const out = 'dist/handline-voice';
  const sources = [
    '../../tools/voice/main.swift',
    '../../tools/voice/Recorder.swift',
    '../phone/modules/handline-link/ios/Dictation.swift',
    '../../tools/build-voice.sh',
  ];
  const built = fs.existsSync(out) ? fs.statSync(out).mtimeMs : 0;
  if (sources.some((f) => fs.statSync(f).mtimeMs > built)) {
    try {
      execFileSync('bash', ['../../tools/build-voice.sh', process.arch === 'x64' ? 'amd64' : 'arm64', 'dist'], { stdio: 'inherit' });
    } catch {
      console.warn('build: the speech helper did not build; the app runs without speech');
    }
  }
}
