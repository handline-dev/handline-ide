import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { afterEach, beforeEach, describe, it } from 'node:test';
import assert from 'node:assert/strict';
import { pieceKey, usePiece, type Piece } from '#src/release-pieces.ts';

let top: string;
beforeEach(() => {
  top = fs.mkdtempSync(path.join(os.tmpdir(), 'pieces-test-'));
  fs.writeFileSync(path.join(top, 'in.txt'), 'one');
});
afterEach(() => fs.rmSync(top, { recursive: true, force: true }));

const keyOf = (arch = 'arm64', probe = 'v1') => pieceKey({ top, arch, inputs: ['in.txt'], probes: [['echo', probe]] });

describe('pieceKey', () => {
  it('changes with an input, the architecture or a probe, and not otherwise', () => {
    const first = keyOf();
    assert.equal(keyOf(), first);
    assert.notEqual(keyOf('x64'), first);
    assert.notEqual(keyOf('arm64', 'v2'), first);
    fs.writeFileSync(path.join(top, 'in.txt'), 'two');
    assert.notEqual(keyOf(), first);
  });
});

const make = (built: string[]): Piece => ({
  name: 'p',
  arch: 'arm64',
  inputs: ['in.txt'],
  probes: [],
  build: async (stage) => {
    built.push(stage);
    fs.mkdirSync(stage, { recursive: true });
    fs.writeFileSync(path.join(stage, 'out'), 'made');
  },
});

describe('usePiece', () => {
  it('builds on a miss, reuses on a hit, and rebuilds when an input changes', async () => {
    const cacheDir = path.join(top, 'cache');
    const built: string[] = [];
    const lines: string[] = [];
    const use = (bin: string) => usePiece({ piece: make(built), top, bin, cacheDir, log: (l) => lines.push(l) });
    await use(path.join(top, 'bin1'));
    await use(path.join(top, 'bin2'));
    assert.equal(built.length, 1);
    assert.equal(fs.readFileSync(path.join(top, 'bin2', 'out'), 'utf8'), 'made');
    assert.match(lines[0], /^built p /);
    assert.match(lines[1], /^cached p [0-9a-f]{16}$/);
    fs.writeFileSync(path.join(top, 'in.txt'), 'two');
    await use(path.join(top, 'bin3'));
    assert.equal(built.length, 2);
  });

  it('builds straight into the folder when no cache is named', async () => {
    const built: string[] = [];
    const bin = path.join(top, 'bin');
    await usePiece({ piece: make(built), top, bin, log: () => {} });
    assert.deepEqual(built, [bin]);
  });
});
