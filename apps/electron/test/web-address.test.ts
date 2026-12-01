import assert from 'node:assert/strict';
import { test } from 'node:test';
import { attachable, showable } from '#src/web-address.ts';

test('a web tab starts on http(s) or the blank page an agent starts on, and goes or opens popups only to http(s)', () => {
  for (const ok of ['https://example.com/', 'http://localhost:5173', 'about:blank']) assert.equal(attachable(ok), true, ok);
  for (const no of ['about:blank#x', 'about:srcdoc', 'file:///etc/passwd', 'javascript:alert(1)']) assert.equal(attachable(no), false, no);
  assert.equal(showable('about:blank'), false);
  assert.equal(showable('https://example.com/'), true);
});
