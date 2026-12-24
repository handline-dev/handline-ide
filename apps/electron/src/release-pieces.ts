// Reuse of the release's pieces that rarely change (tmux, the voice and computer-use helpers, the notices file): each is kept under a key
// made of every input its build reads (the files, the toolchain's versions, the architecture), so a hit copies the built files in and a
// miss builds as before. Off unless a cache folder is named (HANDLINE_PIECE_CACHE); a Stable build never reads it.
import { execFileSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';

/** Every file under the given paths (a folder is walked), in a fixed order. */
function filesUnder(top: string, paths: string[]): string[] {
  const found: string[] = [];
  const walk = (p: string) => {
    if (fs.statSync(p).isDirectory()) {
      for (const name of fs.readdirSync(p).sort()) if (name !== '.build') walk(path.join(p, name));
    } else found.push(p);
  };
  for (const p of paths) walk(path.resolve(top, p));
  return found;
}

/** The key of one piece: the hash of its inputs' contents, the output of each toolchain probe command, and the architecture. */
export function pieceKey({ top, arch, inputs, probes }: { top: string; arch: string; inputs: string[]; probes: string[][] }): string {
  const hash = createHash('sha256').update(`arch ${arch}\n`);
  for (const file of filesUnder(top, inputs))
    hash
      .update(`file ${path.relative(top, file)}\n`)
      .update(fs.readFileSync(file))
      .update('\n');
  for (const [cmd, ...args] of probes)
    hash.update(`probe ${cmd} ${args.join(' ')}\n${execFileSync(cmd, args, { encoding: 'utf8', cwd: top })}\n`);
  return hash.digest('hex').slice(0, 16);
}

export type Piece = {
  name: string;
  arch: string;
  inputs: string[];
  probes: string[][];
  /** Builds the piece into the folder it is given, which mirrors the app's bin folder. */
  build: (stage: string) => Promise<void>;
};

const used = new Set<string>();

/** Puts the piece's built files into `bin`: from the cache when its key is there, else by building it (and keeping it for the next run). */
export async function usePiece({
  piece,
  top,
  bin,
  cacheDir,
  log,
}: {
  piece: Piece;
  top: string;
  bin: string;
  cacheDir?: string;
  log: (line: string) => void;
}): Promise<void> {
  if (!cacheDir) return piece.build(bin);
  const key = pieceKey({ top, arch: piece.arch, inputs: piece.inputs, probes: piece.probes });
  const name = `${piece.name}-${piece.arch}-${key}`;
  const entry = path.join(cacheDir, name);
  used.add(name);
  const copy = { recursive: true, verbatimSymlinks: true } as const;
  fs.mkdirSync(bin, { recursive: true });
  if (fs.existsSync(entry)) {
    fs.cpSync(entry, bin, copy);
    log(`cached ${piece.name} ${key}`);
    return;
  }
  const stage = fs.mkdtempSync(path.join(os.tmpdir(), 'piece-'));
  try {
    await piece.build(stage);
    fs.cpSync(stage, bin, copy);
    fs.mkdirSync(cacheDir, { recursive: true });
    const partial = `${entry}.partial-${process.pid}-${Date.now()}`;
    fs.cpSync(stage, partial, copy);
    fs.renameSync(partial, entry);
    log(`built ${piece.name} ${key}`);
  } finally {
    fs.rmSync(stage, { recursive: true, force: true });
  }
}

/** Removes the cache's entries this run did not use, so the cache never holds more than one build's pieces. */
export function pruneUnused(cacheDir: string): void {
  if (!fs.existsSync(cacheDir)) return;
  for (const name of fs.readdirSync(cacheDir)) if (!used.has(name)) fs.rmSync(path.join(cacheDir, name), { recursive: true, force: true });
}
