import { test } from 'node:test';
import assert from 'node:assert/strict';
import path from 'node:path';
import { Linter } from 'eslint';
import tseslint from 'typescript-eslint';
import { bannedWord, copyRule, isSentence } from '#eslint/copy.js';

const file = path.resolve(import.meta.dirname, '../../../apps/web/src/zz.tsx');

function lint(code: string, baseline: Record<string, string[]> = {}, filename = file): string[] {
  const linter = new Linter({ cwd: path.resolve(import.meta.dirname, '../../..') });
  const messages = linter.verify(
    code,
    [
      {
        files: ['**/*.{ts,tsx}'],
        languageOptions: { parser: tseslint.parser, parserOptions: { ecmaFeatures: { jsx: true } } },
        plugins: { handline: { rules: { copy: copyRule } } },
        rules: { 'handline/copy': ['error', { baseline }] },
      },
    ],
    { filename },
  );
  return messages.map((m) => m.messageId ?? m.message);
}

test('a sentence fails', () => {
  assert.deepEqual(lint('const a = <p>Nothing here yet.</p>;'), ['sentence']);
  assert.deepEqual(lint('const a = <p>Waiting for the device to calm down first</p>;'), ['sentence']);
  assert.deepEqual(lint('const a = <input placeholder="Say what the agent should do." />;'), ['sentence']);
  assert.deepEqual(lint('const a = <b title={`Start it now.`} />;'), ['sentence']);
});

test('a label passes', () => {
  assert.deepEqual(lint('const a = <button title="Start now">Waiting · device busy</button>;'), []);
  assert.deepEqual(lint('const a = <p>v1.2.3</p>;'), []);
});

test('a baseline entry passes once per listing, a new sentence fails', () => {
  const baseline = { 'apps/web/src/zz.tsx': ['No changes.'] };
  assert.deepEqual(lint('const a = <p>No changes.</p>;', baseline), []);
  assert.deepEqual(lint('const a = <><p>No changes.</p><p>No changes.</p></>;', baseline), ['sentence']);
  assert.deepEqual(lint('const a = <p>Nothing here.</p>;', baseline), ['stale', 'sentence']);
});

test('a baseline entry that is gone fails, so the list only shrinks', () => {
  assert.deepEqual(lint('const a = <p>Changes</p>;', { 'apps/web/src/zz.tsx': ['No changes.'] }), ['stale']);
});

test('a copy-ok line is allowed', () => {
  assert.deepEqual(lint('const a = <p>{/* copy-ok */}A sentence the page needs.</p>;'), []);
});

test('the sentence test', () => {
  assert.equal(isSentence('Start now'), false);
  assert.equal(isSentence('…'), false);
  assert.equal(isSentence('Done.'), true);
  assert.equal(isSentence('one two three four five six seven'), true);
});

test('an old word for a chosen one fails, copy-ok allows it', () => {
  assert.deepEqual(lint('const a = <p>Needs you</p>;'), ['banned']);
  assert.deepEqual(lint('const a = <b title="Add workspace" />;'), ['banned']);
  assert.deepEqual(lint('const a = <p>Your turn</p>;'), []);
  assert.deepEqual(lint('const a = <p>{/* copy-ok */}On hold</p>;'), []);
  assert.equal(bannedWord('this Machine'), 'Machine');
  assert.equal(bannedWord('two machines'), 'machines');
  assert.equal(bannedWord('Resume'), 'Resume');
  assert.equal(bannedWord('Resume all'), null);
});

const ts = path.resolve(import.meta.dirname, '../../../apps/web/src/zz.ts');

test('a string is read wherever it is written: a constant, a toast, an object value, a return, a .ts file', () => {
  assert.deepEqual(lint("const A = 'Nothing waits on you.';"), ['banned', 'sentence']);
  assert.deepEqual(lint("toast('The page did not load.');"), ['sentence']);
  assert.deepEqual(lint("const o = { note: 'Each one runs on its own clock time.' };"), ['sentence']);
  assert.deepEqual(lint('const f = (n: string) => `Updating ${n} on a machine`;', {}, ts), ['banned']);
  assert.deepEqual(lint("const a = <p>{ok ? 'Sent' : 'Not sent: try again later.'}</p>;"), ['sentence']);
});

test('a string no screen shows passes: imports, keys, compared values, class names, code, a lone lowercase token', () => {
  assert.deepEqual(lint("import x from './a machine path.ts';"), []);
  assert.deepEqual(lint("const o = { 'Needs you': 1 };"), []);
  assert.deepEqual(lint("if (s === 'On hold now.') f();"), []);
  assert.deepEqual(lint('const a = <p className="flex items-center gap-2 text-sm text-muted truncate">x</p>;'), []);
  assert.deepEqual(lint("cn('flex items-center gap-2 text-sm text-muted truncate');"), []);
  assert.deepEqual(lint('el.style.transform = `translate(${x}px, ${y}px) matrix(1, 0, ${s}, 1, 0, 0)`;'), []);
  assert.deepEqual(lint("const k = 'queued';"), []);
  assert.deepEqual(
    lint('const S = `(() => { const el = document.activeElement; if (el) return the field the person typed into; })()`;'),
    [],
  );
});

test("a raw error's words are read, its length is not", () => {
  assert.deepEqual(lint("throw new Error('the daemon did not answer the call in time, so it gave up');"), ['banned']);
  assert.deepEqual(lint("throw new Error('the call did not answer in time, so it gave up.');"), []);
});
