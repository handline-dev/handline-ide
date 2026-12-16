import { test } from 'node:test';
import assert from 'node:assert/strict';
import { PAGE_SETTINGS, releasesPage } from '#src/shell.ts';

test('the shell forwards what the status bar resource area writes', () => {
  for (const key of ['keep_awake']) assert.ok((PAGE_SETTINGS as readonly string[]).includes(key), key);
});

test("the releases page is the channel's own, and every release when the channel is not known", () => {
  const all = 'https://github.com/o/r/releases?';
  assert.equal(releasesPage('o/r', 'stable'), `${all}q=prerelease%3Afalse&expanded=true`);
  assert.equal(releasesPage('o/r', 'nightly'), `${all}q=prerelease%3Atrue%20Nightly&expanded=true`);
  assert.equal(releasesPage('o/r', 'canary'), `${all}q=prerelease%3Atrue%20Canary&expanded=true`);
  assert.equal(releasesPage('o/r', null), `${all}expanded=true`);
});
