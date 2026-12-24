// Makes the installable apps (`pnpm package [version] [arm64|x64]...`): web and main once, then per architecture its daemon, CLI and
// one electron-builder run. Output in release/: Handline-<version>-<arch>.dmg, -<arch>-mac.zip, and the update file that architecture
// reads on the build's channel (HANDLINE_CHANNEL, Stable when unset): <channel>-mac.yml or <channel>-x64-mac.yml, Stable's named latest.
import { spawn } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import { pruneUnused, usePiece, type Piece } from '#src/release-pieces.ts';
import { isChannel, ymlFile } from '#src/update-channel.ts';

const here = import.meta.dirname;
const top = path.resolve(here, '../..');
const version = process.argv[2] ?? 'dev';
const channel = isChannel(process.env.HANDLINE_CHANNEL) ? process.env.HANDLINE_CHANNEL : 'stable';
const archs = process.argv.length > 3 ? process.argv.slice(3) : ['arm64', 'x64'];
if (archs.some((a) => a !== 'arm64' && a !== 'x64')) {
  console.error('usage: pnpm package [version] [arm64|x64]...');
  process.exit(2);
}

// Runs one command, its output prefixed with the architecture it belongs to; resolves with its exit status. `onLine` sees each line.
function run({
  cmd,
  args,
  cwd = top,
  env = process.env,
  tag = '',
  onLine,
}: {
  cmd: string;
  args: string[];
  cwd?: string;
  env?: NodeJS.ProcessEnv;
  tag?: string;
  onLine?: (line: string) => void;
}): Promise<number> {
  return new Promise((resolve) => {
    const child = spawn(cmd, args, { cwd, env, stdio: ['ignore', 'pipe', 'pipe'] });
    for (const [stream, sink] of [
      [child.stdout, process.stdout],
      [child.stderr, process.stderr],
    ] as const) {
      let rest = '';
      const emit = (line: string) => {
        sink.write(`${tag}${line}\n`);
        onLine?.(line);
      };
      stream.on('data', (chunk: Buffer) => {
        const lines = (rest + chunk.toString()).split('\n');
        rest = lines.pop() ?? '';
        lines.forEach(emit);
      });
      stream.on('end', () => rest && emit(rest));
    }
    child.on('error', () => resolve(1));
    child.on('close', (code) => resolve(code ?? 1));
  });
}

// Pieces that rarely change are reused from this folder when the workflow restored one; a Stable build always builds them clean.
const pieceCache = channel === 'stable' ? undefined : process.env.HANDLINE_PIECE_CACHE || undefined;
// The Go packages the daemon and CLI link: the notices name their modules, so an import that moves the set changes the notices without go.mod moving.
const goDependencies = ['sh', '-c', 'cd go && GOOS=darwin CGO_ENABLED=0 go list -deps -f "{{.ImportPath}}" ./cmd/handlined ./cmd/hl'];
const clangProbe = ['clang', '--version'];
const swiftProbes = [
  ['xcodebuild', '-version'],
  ['xcrun', 'swiftc', '--version'],
  ['sw_vers', '-productVersion'],
];

async function must(options: Parameters<typeof run>[0]): Promise<void> {
  const status = await run(options);
  if (status !== 0) process.exit(status);
}

await must({ cmd: 'pnpm', args: ['--filter', '@handline/web', 'build'] });
await must({ cmd: 'node', args: ['build.ts'], cwd: here });
const release = path.join(here, 'release');
fs.rmSync(release, { recursive: true, force: true });
// The architectures build side by side: each writes its own dist/darwin-<arch> and release/<arch>, so the two waits on Apple's notarization overlap.
// The second builder starts once the first has begun signing (its temporary keychain is made by then), so the two never import the certificate together.
let firstSigning: () => void = () => {};
const firstSigningSeen = new Promise<void>((resolve) => (firstSigning = resolve));
async function build(arch: string, index: number): Promise<void> {
  const tag = `[${arch}] `;
  const bin = path.join(top, 'dist', `darwin-${arch}`);
  const goarch = arch === 'x64' ? 'amd64' : 'arm64';
  await must({ tag, cmd: 'bash', args: ['tools/build-darwin.sh', version, goarch, bin] });
  const shell = (script: string) => (stage: string) => must({ tag, cmd: 'bash', args: [script, goarch, stage] });
  const pieces: Piece[] = [
    // Inputs of each: what its script reads (the script itself, sources it names), and the compiler it runs.
    {
      name: 'tmux',
      arch,
      inputs: ['tools/build-tmux.sh'],
      probes: [clangProbe, ...swiftProbes],
      build: shell('tools/build-tmux.sh'),
    },
    {
      // The notices of what the app carries (the app menu's Open Source Licenses opens this file): npm packages and Go modules by their lockfiles.
      name: 'notices',
      arch,
      inputs: ['tools/notices.mjs', 'pnpm-lock.yaml', 'go/go.mod', 'go/go.sum'],
      probes: [['node', '--version'], ['go', 'version'], goDependencies],
      build: async (stage) => {
        fs.mkdirSync(path.join(stage, 'licenses'), { recursive: true });
        await must({ tag, cmd: 'node', args: ['tools/notices.mjs', 'mac', path.join(stage, 'licenses', 'THIRD-PARTY-NOTICES.txt')] });
      },
    },
    {
      name: 'voice',
      arch,
      inputs: ['tools/build-voice.sh', 'tools/voice', 'apps/phone/modules/handline-link/ios/Dictation.swift'],
      probes: swiftProbes,
      build: shell('tools/build-voice.sh'),
    },
    {
      name: 'computer-use',
      arch,
      inputs: ['tools/build-computer-use.sh', 'native/computer-use-macos'],
      probes: swiftProbes,
      build: shell('tools/build-computer-use.sh'),
    },
  ];
  for (const piece of pieces) await usePiece({ piece, top, bin, cacheDir: pieceCache, log: (line) => console.log(`${tag}${line}`) });
  // Electron's own licenses, Chromium's among them, beside the notices.
  const licenses = path.join(bin, 'licenses');
  const electronDist = path.join(top, 'node_modules', 'electron', 'dist');
  fs.copyFileSync(path.join(electronDist, 'LICENSE'), path.join(licenses, 'electron.txt'));
  fs.copyFileSync(path.join(electronDist, 'LICENSES.chromium.html'), path.join(licenses, 'chromium.html'));
  await must({ tag, cmd: 'bash', args: ['tools/build-agent-start.sh', goarch, bin] });
  // The natural voice's addon (src/voice/natural-app.ts), on Apple silicon only: sherpa-onnx ships no other Mac build we carry.
  const sherpa = path.join(bin, 'sherpa');
  fs.rmSync(sherpa, { recursive: true, force: true });
  if (arch === 'arm64') {
    const from = path.join(top, 'node_modules', 'sherpa-onnx-darwin-arm64');
    fs.mkdirSync(sherpa, { recursive: true });
    for (const f of ['sherpa-onnx.node', 'libsherpa-onnx-c-api.dylib', 'libonnxruntime.dylib'])
      fs.copyFileSync(path.join(from, f), path.join(sherpa, f));
  }
  const out = path.join(release, arch);
  if (index > 0) await Promise.race([firstSigningSeen, new Promise((r) => setTimeout(r, 4 * 60_000).unref())]);
  const status = await run({
    tag,
    onLine: (line) => index === 0 && /signing|notariz/i.test(line) && firstSigning(),
    cmd: 'pnpm',
    args: [
      'exec',
      'electron-builder',
      '--mac',
      `--${arch}`,
      '--config',
      'electron-builder.config.mjs',
      `-c.extraMetadata.version=${version === 'dev' ? '0.0.0-dev' : version}`,
      `-c.directories.output=${out}`,
    ],
    cwd: here,
    env: { ...process.env, HANDLINE_BIN: bin },
  });
  firstSigning();
  if (status !== 0) throw new Error(`${arch}: electron-builder failed (${status})`);
  for (const f of fs.readdirSync(out)) {
    if (!/\.(dmg|zip|blockmap|yml)$/.test(f)) continue;
    fs.renameSync(path.join(out, f), path.join(release, f === 'latest-mac.yml' ? ymlFile(channel, arch === 'x64' ? 'x64' : 'arm64') : f));
  }
  fs.rmSync(out, { recursive: true, force: true });
}

const results = await Promise.allSettled(archs.map(build));
if (pieceCache) pruneUnused(pieceCache);
const failed = results.flatMap((r) => (r.status === 'rejected' ? [String(r.reason)] : []));
if (failed.length > 0) {
  console.error(failed.join('\n'));
  process.exit(1);
}
