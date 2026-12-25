import { after, test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { agentRoot, ownFiles } from '#src/web-agent-files.ts';

const made = fs.mkdtempSync(path.join(os.tmpdir(), 'hl-files-'));
const root = fs.realpathSync(made);
after(() => fs.rmSync(root, { recursive: true, force: true }));
const wt = path.join(root, 'wt');
fs.mkdirSync(path.join(wt, 'sub'), { recursive: true });
fs.mkdirSync(path.join(root, 'wt-other'));
fs.writeFileSync(path.join(wt, 'a.txt'), 'a');
fs.writeFileSync(path.join(wt, 'sub', 'b.txt'), 'b');
fs.writeFileSync(path.join(root, 'secret.txt'), 's');
fs.writeFileSync(path.join(root, 'wt-other', 'c.txt'), 'c');
fs.symlinkSync(path.join(root, 'secret.txt'), path.join(wt, 'link-out.txt'));
fs.symlinkSync(path.join(wt, 'a.txt'), path.join(wt, 'link-in.txt'));
fs.symlinkSync(wt, path.join(root, 'wt-link'));

const mine = async () => wt;
const never = async (): Promise<string> => assert.fail('the folder is not asked for');

test('a file of the worktree goes to a file input and a drop by its real path, and the rest of the command as it came', async () => {
  const input = await ownFiles(
    'DOM.setFileInputFiles',
    { objectId: 'o', files: [path.join(wt, 'a.txt'), path.join(wt, 'link-in.txt')] },
    mine,
  );
  assert.deepEqual(input, { objectId: 'o', files: [path.join(wt, 'a.txt'), path.join(wt, 'a.txt')] });
  const data = { items: [], files: [path.join(wt, 'sub', '..', 'sub', 'b.txt')], dragOperationsMask: 1 };
  const drop = await ownFiles('Input.dispatchDragEvent', { type: 'drop', x: 1, y: 2, data }, mine);
  assert.deepEqual(drop, { type: 'drop', x: 1, y: 2, data: { ...data, files: [path.join(wt, 'sub', 'b.txt')] } });
  const linked = await ownFiles('DOM.setFileInputFiles', { files: [path.join(root, 'wt-link', 'a.txt')] }, async () =>
    path.join(root, 'wt-link'),
  );
  assert.deepEqual(linked, { files: [path.join(wt, 'a.txt')] }, 'a worktree reached by a link is its real folder');
});

test('any other path is refused with one answer: outside, a link out, a folder, a folder beside it, one not there, one not whole', async () => {
  const refused = [
    path.join(root, 'secret.txt'),
    path.join(wt, 'link-out.txt'),
    path.join(wt, '..', 'secret.txt'),
    path.join(root, 'wt-other', 'c.txt'),
    path.join(wt, 'sub'),
    wt,
    path.join(wt, 'nope.txt'),
    'a.txt',
    7,
  ];
  for (const f of refused) {
    const why = new RegExp(`^Error: .* is not a file in your worktree ${wt}$`);
    await assert.rejects(ownFiles('DOM.setFileInputFiles', { files: [path.join(wt, 'a.txt'), f] }, mine), why, String(f));
    await assert.rejects(ownFiles('Input.dispatchDragEvent', { type: 'drop', data: { items: [], files: [f] } }, mine), why, String(f));
  }
  await assert.rejects(ownFiles('DOM.setFileInputFiles', { files: path.join(wt, 'a.txt') }, mine), /a list of whole paths/);
  await assert.rejects(ownFiles('DOM.setFileInputFiles', {}, mine), /a list of whole paths/);
});

test('a command that names no file goes as it came, and the folder is not asked for', async () => {
  const asked = [
    ['DOM.setFileInputFiles', { objectId: 'o', files: [] }],
    [
      'Input.dispatchDragEvent',
      { type: 'dragOver', x: 1, y: 2, data: { items: [{ mimeType: 'text/plain', data: 'x' }], dragOperationsMask: 1 } },
    ],
    ['Input.dispatchDragEvent', { type: 'drop', data: { items: [], files: [] } }],
    ['Input.dispatchDragEvent', { type: 'drop' }],
    ['Input.dispatchDragEvent', { type: 'drop', data: null }],
    ['Runtime.evaluate', { expression: '1', files: ['/etc/passwd'] }],
  ] as const;
  for (const [method, params] of asked) assert.equal(await ownFiles(method, params, never), params, JSON.stringify(params));
});

test('why the agent may give no file is the answer: none drives the page, it runs elsewhere, it has no worktree, or that is gone', async () => {
  const users: Record<string, { agent: string; node: string }> = {
    here: { agent: 'a', node: 'mac' },
    there: { agent: 'a', node: 'far' },
    bare: { agent: 'none', node: 'mac' },
    lost: { agent: 'fails', node: 'mac' },
  };
  const asked: string[] = [];
  const rootOf = agentRoot<string>({
    user: (page) => users[page],
    away: (node) => node !== 'mac',
    worktreeOf: async (agent) => {
      asked.push(agent);
      if (agent === 'fails') throw new Error('no daemon');
      return agent === 'a' ? wt : null;
    },
  });
  assert.equal(await rootOf('here'), wt);
  await assert.rejects(rootOf('nobody'), /no agent drives this page/);
  await assert.rejects(rootOf('there'), /another machine than you run on/);
  assert.deepEqual(asked, ['a'], 'an agent elsewhere is refused before anything is looked up');
  await assert.rejects(rootOf('bare'), /you have none/);
  await assert.rejects(rootOf('lost'), /you have none/);
  const files = { files: [path.join(wt, 'a.txt')] };
  await assert.rejects(
    ownFiles('DOM.setFileInputFiles', files, () => rootOf('there')),
    /another machine/,
  );
  await assert.rejects(
    ownFiles('DOM.setFileInputFiles', files, async () => path.join(root, 'gone')),
    /is not on the machine this page is shown on/,
  );
});
