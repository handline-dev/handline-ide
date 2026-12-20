import { test } from 'node:test';
import assert from 'node:assert/strict';
import { type Directory } from '#src/names.ts';
import { previewText } from '#src/preview.ts';

const dir: Directory = {
  agents: [{ key: 'a10', name: 'ui', workspace: 'w1' }],
  people: [
    {
      key: 'p1',
      display_name: 'Sam',
      handle: null,
      role: 'owner',
      removed: false,
      invited_until: null,
      invited_at: null,
      here: false,
      office: null,
    },
  ],
  workspaces: [],
};

test('a stored ref, a bare key and an @key read as names', () => {
  assert.equal(previewText(dir, 'Commented: <@a10> and p1, ask @a10'), 'Commented: @ui and Sam, ask ui');
});

test('marks, Markdown and image links drop to plain words on one line', () => {
  const text = '**Look** at `this`\n\n![the bar](attachment:abc123) ![](attachment:def456)\n```marks [{"n":1}]```';
  assert.equal(previewText(dir, text), 'Look at this the bar Image');
  assert.equal(previewText(dir, '> quoted [link](https://x.io)'), 'quoted link');
  assert.equal(previewText(dir, 'see ![the list](https://x.io/y.png)'), 'see the list');
});

test('no text is an empty line', () => {
  assert.equal(previewText(dir, null), '');
  assert.equal(previewText(dir, undefined), '');
});
