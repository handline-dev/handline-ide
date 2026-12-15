// Reads several screens share: the sign-in and a folder's files live in the cluster's own cache, so one ask serves every reader and a
// cluster keeps its own.
import { afterEach, expect, it } from 'vitest';
import { useFolderFiles, useSignIn } from '#src/index.ts';
import { mount, openStore, probe, stubClient, unmount, until } from '#test/harness.tsx';

afterEach(unmount);

const signedOut = { signed_in: false, email: null, owner: true, pending: null, error: null };

it('the sign-in is read once for every screen that shows it, and an older daemon that cannot answer reads as signed in', async () => {
  const c = stubClient((m) => (m === 'signin.status' ? signedOut : {}));
  const v = probe(() => {
    const one = useSignIn();
    const two = useSignIn();
    return [one.state, two.state];
  });
  await mount(openStore(c), v.node);
  await until(() => v.get()[0] === 'out' && v.get()[1] === 'out', 'both signed out');
  expect(c.count('signin.status')).toBe(1);
  await unmount();

  const old = stubClient((m) => {
    if (m === 'signin.status') throw new Error('unknown method');
    return {};
  });
  const w = probe(() => useSignIn().state);
  await mount(openStore(old), w.node);
  await until(() => w.get() === 'in', 'signed in');
});

it("a folder's files are read once for every viewer of it; a failed read is no files", async () => {
  const files = [{ path: 'a.txt', name: 'a.txt', mime: 'text/plain', size: 1 }];
  const c = stubClient((m, p) => {
    if (m !== 'attachment.files') return {};
    if (p.id === 'bad') throw new Error('id is a folder');
    return { files };
  });
  const v = probe(() => {
    const one = useFolderFiles('f1');
    const two = useFolderFiles('f1');
    const bad = useFolderFiles('bad');
    return [one, two, bad];
  });
  await mount(openStore(c), v.node);
  await until(() => v.get()[0] && v.get()[2], 'the reads');
  expect(v.get()[1]).toEqual(files);
  expect(v.get()[2]).toEqual([]);
  expect(c.count('attachment.files')).toBe(2);
});
