import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import { test } from 'node:test';

test('stop all leaves another agent’s phone alone', () => {
  const root = fs.mkdtempSync(path.resolve('.bench/phone-owner-test-'));
  const phones = path.join(root, 'app-instances', 'phones');
  const bin = path.join(root, 'bin');
  fs.mkdirSync(phones, { recursive: true });
  fs.mkdirSync(bin);
  fs.writeFileSync(path.join(bin, 'xcrun'), '#!/bin/sh\nexit 0\n', { mode: 0o755 });
  const prefix = path.basename(process.cwd());
  const own = path.join(phones, `${prefix}--own.json`);
  const other = path.join(phones, `${prefix}--other.json`);
  fs.writeFileSync(own, JSON.stringify({ owner: 'first', udid: 'own' }));
  fs.writeFileSync(other, JSON.stringify({ owner: 'second', udid: 'other' }));
  try {
    const result = spawnSync(process.execPath, ['tools/app.mjs', 'stop', '--all'], {
      env: { ...process.env, HANDLINE_HOME: root, HANDLINE_AGENT: 'first', PATH: `${bin}:${process.env.PATH}` },
      encoding: 'utf8',
    });
    assert.equal(result.status, 0, result.stderr);
    assert.equal(fs.existsSync(own), false);
    assert.equal(fs.existsSync(other), true);
  } finally {
    fs.rmSync(root, { recursive: true, force: true });
  }
});
