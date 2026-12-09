import { test } from 'node:test';
import assert from 'node:assert/strict';
import path from 'node:path';
import { Linter } from 'eslint';
import tseslint from 'typescript-eslint';
import { alertRule, asyncClickRule, emptyCatchRule } from '#eslint/actions.js';

const root = path.resolve(import.meta.dirname, '../../..');

function lint(code: string, file = 'apps/web/src/zz.tsx'): string[] {
  const linter = new Linter({ cwd: root });
  const messages = linter.verify(
    code,
    [
      {
        files: ['**/*.tsx'],
        languageOptions: { parser: tseslint.parser, parserOptions: { ecmaFeatures: { jsx: true } } },
        plugins: { actions: { rules: { alert: alertRule, 'empty-catch': emptyCatchRule, 'async-click': asyncClickRule } } },
        rules: {
          'actions/alert': ['error', { allow: ['src/ui/LoadFailed.tsx'] }],
          'actions/empty-catch': 'error',
          'actions/async-click': 'error',
        },
      },
    ],
    { filename: path.join(root, file) },
  );
  return messages.map((m) => m.messageId ?? m.message);
}

test('role="alert" only in the parts allowed', () => {
  assert.deepEqual(lint('const a = <p role="alert">Failed</p>;'), ['alert']);
  assert.deepEqual(lint('const a = <p role="alert">Failed</p>;', 'apps/web/src/ui/LoadFailed.tsx'), []);
  assert.deepEqual(lint('const a = <p role="status">Saved</p>;'), []);
});

test('an empty catch around a call fails unless it says why', () => {
  assert.deepEqual(lint('try { go(); } catch {}'), ['empty']);
  assert.deepEqual(lint('void go().catch(() => {});'), ['empty']);
  assert.deepEqual(lint('void go().catch(() => undefined);'), ['empty']);
  assert.deepEqual(lint('void go().catch(() => {}); // the next tick tries again'), []);
  assert.deepEqual(lint('try { go(); } catch { /* gone: nothing to tell */ }'), []);
  assert.deepEqual(lint('void go().catch((e) => toastFailed("Not done", e));'), []);
  assert.deepEqual(lint('try { x = 1; } catch {}'), []);
});

test('a click that waits on a call goes through go', () => {
  assert.deepEqual(lint('const a = <b onClick={async () => { await save(); }} />;'), ['click']);
  assert.deepEqual(lint('const a = <b onClick={() => void save().then(close)} />;'), ['click']);
  assert.deepEqual(lint('const a = <b onClick={() => void run.go(() => save()).then((ok) => ok && close())} />;'), []);
  assert.deepEqual(lint('const a = <b onClick={async () => { await go(save); }} />;'), []);
  assert.deepEqual(lint('const a = <b onClick={() => void save().catch(refused)} />;'), []);
  assert.deepEqual(lint('const a = <b onClick={() => setOpen(true)} />;'), []);
});

test('a click that fires a mutation goes through go', () => {
  assert.deepEqual(lint('const a = <b onClick={() => pin.mutate({ desk })} />;'), ['click']);
  assert.deepEqual(lint('const a = <b onClick={() => { close(); set.mutateAsync({ x }); }} />;'), ['click']);
  assert.deepEqual(lint('const a = <b onClick={() => void run.go(() => pin.mutateAsync({ desk }))} />;'), []);
  assert.deepEqual(lint('const a = <b busy={pin.isPending} onClick={() => pin.mutate({ desk })} />;'), []);
  assert.deepEqual(lint('const a = <b busy={other.isPending} onClick={() => pin.mutate({ desk })} />;'), ['click']);
  assert.deepEqual(lint('const a = <MenuItem onClick={() => pin.mutate({ desk })} />;'), []);
});
