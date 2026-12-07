import { test } from 'node:test';
import assert from 'node:assert/strict';
import { findRelease, findVersion, isChannel, ymlFile } from '#src/update-channel.ts';

const API = 'https://api.github.com/repos/o/r/releases';
const DL = 'https://github.com/o/r/releases/download';
const rel = (tag: string, files: string[], { draft = false } = {}) => ({ tag_name: tag, draft, assets: files.map((name) => ({ name })) });

/** A GitHub API stand-in: the list pages and the release marked Latest, recording each address asked. */
function api(pages: unknown[][], latest: unknown = null) {
  const asked: string[] = [];
  const json = async (url: string) => {
    asked.push(url);
    if (url === `${API}/latest`) return latest;
    const page = Number(new URL(url).searchParams.get('page'));
    return pages[page - 1] ?? [];
  };
  return { asked, json };
}

test('each channel and architecture has its own update file, Stable keeping the latest name', () => {
  assert.equal(ymlFile('canary', 'arm64'), 'canary-mac.yml');
  assert.equal(ymlFile('canary', 'x64'), 'canary-x64-mac.yml');
  assert.equal(ymlFile('nightly', 'x64'), 'nightly-x64-mac.yml');
  assert.equal(ymlFile('stable', 'arm64'), 'latest-mac.yml');
  assert.equal(ymlFile('stable', 'x64'), 'latest-x64-mac.yml');
  assert.equal(isChannel('canary'), true);
  assert.equal(isChannel('edge'), false);
});

test('Canary and Nightly take the newest non-draft release holding their file, past a newer one of the other channel', async () => {
  const a = api([
    [
      rel('v0.1.9', ['canary-mac.yml', 'canary-x64-mac.yml'], { draft: true }),
      rel('v0.1.8', ['canary-mac.yml', 'canary-x64-mac.yml']),
      rel('v0.1.7', ['nightly-mac.yml', 'nightly-x64-mac.yml']),
    ],
  ]);
  assert.equal(await findRelease({ repo: 'o/r', channel: 'canary', arch: 'arm64', json: a.json }), `${DL}/v0.1.8`);
  assert.equal(await findRelease({ repo: 'o/r', channel: 'nightly', arch: 'x64', json: a.json }), `${DL}/v0.1.7`);
});

test('a Nightly beyond the first page is found on the next', async () => {
  const first = Array.from({ length: 100 }, (_, i) => rel(`v0.1.${200 - i}`, ['canary-mac.yml']));
  const a = api([first, [rel('v0.1.100', ['nightly-mac.yml'])]]);
  assert.equal(await findRelease({ repo: 'o/r', channel: 'nightly', arch: 'arm64', json: a.json }), `${DL}/v0.1.100`);
  assert.equal(a.asked.length, 2);
});

test('no release yet: null for each channel', async () => {
  const a = api([[rel('v0.1.1', ['canary-mac.yml'])]]);
  assert.equal(await findRelease({ repo: 'o/r', channel: 'nightly', arch: 'arm64', json: a.json }), null);
  assert.equal(await findRelease({ repo: 'o/r', channel: 'stable', arch: 'arm64', json: a.json }), null);
});

test('Stable is the release marked Latest', async () => {
  const a = api([], { tag_name: 'v0.1.5' });
  assert.equal(await findRelease({ repo: 'o/r', channel: 'stable', arch: 'x64', json: a.json }), `${DL}/v0.1.5`);
  assert.deepEqual(a.asked, [`${API}/latest`]);
});

test("one version's release is found by its tag, with the update file it holds for this architecture, whichever channel it was built for", async () => {
  const tags: Record<string, unknown> = {
    'v0.1.547': rel('v0.1.547', ['canary-mac.yml', 'canary-x64-mac.yml']),
    'v0.1.546': rel('v0.1.546', ['latest-mac.yml'], { draft: true }),
  };
  const json = async (url: string) => tags[decodeURIComponent(url.slice(`${API}/tags/`.length))] ?? null;
  assert.deepEqual(await findVersion({ repo: 'o/r', version: '0.1.547', arch: 'x64', json }), {
    base: `${DL}/v0.1.547`,
    file: 'canary-x64-mac.yml',
  });
  assert.equal(await findVersion({ repo: 'o/r', version: '0.1.546', arch: 'arm64', json }), null, 'a draft');
  assert.equal(await findVersion({ repo: 'o/r', version: '0.1.545', arch: 'arm64', json }), null, 'no such release');
  tags['v0.1.548'] = rel('v0.1.548', ['nightly-x64-mac.yml']);
  assert.equal(await findVersion({ repo: 'o/r', version: '0.1.548', arch: 'arm64', json }), null, 'none for this architecture');
});
