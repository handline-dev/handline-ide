import assert from 'node:assert/strict';
import { test } from 'node:test';
import { linkIn, linkParts } from '#src/text-links.ts';

const links = (text: string) => linkParts(text).filter((_, i) => i % 2);

test('a task, an address, a path and a name are parts of their own; the words round them are kept', () => {
  const text = 'See T1234 at https://example.com/a?b=1, in apps/web/main.tsx:12 for @lead.'; // local-ref-ok
  assert.deepEqual(links(text), ['T1234', 'https://example.com/a?b=1', 'apps/web/main.tsx:12', '@lead']); // local-ref-ok
  assert.equal(linkParts(text).join(''), text);
});

test('what each opens; a name or a plain word opens nothing', () => {
  assert.deepEqual(linkIn('T1234'), { kind: 'task', id: 'T1234' }); // local-ref-ok
  assert.deepEqual(linkIn('https://example.com'), { kind: 'web', url: 'https://example.com' });
  assert.deepEqual(linkIn('~/notes/a.md'), { kind: 'file', path: '~/notes/a.md' });
  assert.equal(linkIn('@lead'), null);
  assert.equal(linkIn('T1'), null);
});
