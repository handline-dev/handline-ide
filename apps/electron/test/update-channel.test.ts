import { test } from 'node:test';
import assert from 'node:assert/strict';
import { findRelease, findVersion, isChannel, ymlFile } from '#src/update-channel.ts';

const DL = 'https://github.com/o/r/releases/download';
const INDEX = 'https://raw.githubusercontent.com/o/r/mac-release-index/channels.json';

test('each channel and architecture has its own update file, Stable keeping the latest name', () => {
  assert.equal(ymlFile('canary', 'arm64'), 'canary-mac.yml');
  assert.equal(ymlFile('canary', 'x64'), 'canary-x64-mac.yml');
  assert.equal(ymlFile('nightly', 'x64'), 'nightly-x64-mac.yml');
  assert.equal(ymlFile('stable', 'arm64'), 'latest-mac.yml');
  assert.equal(ymlFile('stable', 'x64'), 'latest-x64-mac.yml');
  assert.equal(isChannel('canary'), true);
  assert.equal(isChannel('edge'), false);
});

test('the channel index gives the versioned release URL even when Canary is far ahead of Nightly', async () => {
  const json = async (url: string) => {
    assert.equal(url, INDEX);
    return { canary: '0.1.100', nightly: '0.1.10', stable: '0.1.5' };
  };
  assert.equal(await findRelease({ repo: 'o/r', channel: 'canary', json }), `${DL}/v0.1.100`);
  assert.equal(await findRelease({ repo: 'o/r', channel: 'nightly', json }), `${DL}/v0.1.10`);
  assert.equal(await findRelease({ repo: 'o/r', channel: 'stable', json }), `${DL}/v0.1.5`);
});

test('a missing channel, a malformed index and a refused index request have different outcomes', async () => {
  const options = { repo: 'o/r', channel: 'stable' as const };
  assert.equal(await findRelease({ ...options, json: async () => ({ canary: '0.1.1' }) }), null);
  await assert.rejects(findRelease({ ...options, json: async () => ({ stable: '../other' }) }), /index is invalid/);
  await assert.rejects(
    findRelease({
      ...options,
      json: async () => {
        throw new Error('HTTP 403');
      },
    }),
    /HTTP 403/,
  );
});

test('a named release checks the direct asset URLs for this architecture and keeps channel priority', async () => {
  const base = `${DL}/v0.1.547`;
  const checked: string[] = [];
  const exists = async (url: string) => {
    checked.push(url);
    return url === `${base}/canary-x64-mac.yml` || url === `${base}/latest-x64-mac.yml`;
  };
  assert.deepEqual(await findVersion({ repo: 'o/r', version: '0.1.547', arch: 'x64', exists }), {
    base,
    file: 'latest-x64-mac.yml',
  });
  assert.deepEqual(checked, [`${base}/latest-x64-mac.yml`, `${base}/nightly-x64-mac.yml`, `${base}/canary-x64-mac.yml`]);
});

test('a version with no update asset is missing, while a refused request keeps its reason', async () => {
  const options = { repo: 'o/r', version: '0.1.547', arch: 'arm64' as const };
  assert.equal(await findVersion({ ...options, exists: async () => false }), null);
  await assert.rejects(
    findVersion({
      ...options,
      exists: async (url) => {
        if (url.endsWith('/canary-mac.yml')) throw new Error('HTTP 403');
        return false;
      },
    }),
    /HTTP 403/,
  );
});
