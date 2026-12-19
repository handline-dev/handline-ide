import { test } from 'node:test';
import assert from 'node:assert/strict';
import { bundleAt } from '#src/bundle.ts';

test('a packaged app finds its web build, daemon, CLI and speech helper under Resources; a checkout has no bundle', () => {
  assert.deepEqual(bundleAt('/Applications/Handline.app/Contents/Resources', { packaged: true }), {
    web: '/Applications/Handline.app/Contents/Resources/web',
    handlined: '/Applications/Handline.app/Contents/Resources/bin/handlined',
    hl: '/Applications/Handline.app/Contents/Resources/bin/hl',
    voice: '/Applications/Handline.app/Contents/Resources/bin/handline-voice',
  });
  assert.equal(bundleAt('/x', { packaged: false }), null);
});
