// What an unsent message keeps on the device: its files, until they are taken back or dropped.
import { expect, it } from 'vitest';
import { dropKept, keepAdded, takeKept } from '#src/kept-files.ts';
import { files, kept } from '#test/port.ts';

const added = (name: string) => ({
  kind: 'file' as const,
  name,
  files: [{ path: name, file: new File(['hi'], name, { type: 'text/plain' }) }],
});

it('a kept file comes back as it was added, once, and nothing of it is left', async () => {
  keepAdded('ui', added('a.txt'));
  const gone = keepAdded('ui', added('b.txt'));
  dropKept('ui', gone);
  const [back, ...more] = await takeKept('ui');
  expect(more).toEqual([]);
  expect(back).toMatchObject({ kind: 'file', name: 'a.txt', files: [{ path: 'a.txt' }] });
  expect([back.files[0].file.name, back.files[0].file.type, await back.files[0].file.text()]).toEqual(['a.txt', 'text/plain', 'hi']);
  expect([files.size, kept.size]).toEqual([0, 0]);
  expect(await takeKept('ui')).toEqual([]);
});

it('an entry whose file is gone is left out', async () => {
  keepAdded('ui', added('a.txt'));
  files.clear();
  expect(await takeKept('ui')).toEqual([]);
});

it('a file kept while the kept ones are read back stays kept, with its file', async () => {
  keepAdded('ui', added('a.txt'));
  const taking = takeKept('ui');
  keepAdded('ui', added('b.txt'));
  expect((await taking).map((d) => d.name)).toEqual(['a.txt']);
  expect(files.size).toBe(1);
  const [back, ...more] = await takeKept('ui');
  expect([back.name, await back.files[0].file.text(), more]).toEqual(['b.txt', 'hi', []]);
  expect([files.size, kept.size]).toEqual([0, 0]);
});
