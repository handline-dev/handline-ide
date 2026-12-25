// Reads several screens share: the sign-in and a folder's files live in the cluster's own cache, so one ask serves every reader and a
// cluster keeps its own.
import { act, useState } from 'react';
import { afterEach, expect, it } from 'vitest';
import { useFolderFiles, useNameOf, useSignIn } from '#src/index.ts';
import { EVENT_REQUIRED } from '#src/generated/reads.ts';
import { mount, openStore, probe, sleep, stubClient, unmount, until } from '#test/harness.tsx';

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

it('a change of an agent or a person that no name shows leaves every name as drawn; a rename shows', async () => {
  const row = Object.fromEntries(EVENT_REQUIRED['agent.changed'].map((k) => [k, null]));
  const api = { ...row, key: 'a2', name: 'api', workspace: 'w1', founder_unread: 0 };
  let sam = { key: 'p1', display_name: 'Sam', handle: 'sam', waits: 0 };
  const c = stubClient((m) => (m === 'agents.list' ? { agents: [api], cursor: 1 } : m === 'people.list' ? { people: [sam] } : {}));
  let drawn = 0;
  const v = probe(() => {
    drawn++;
    const name = useNameOf();
    return `${name('a2')} ${name('p1')}`;
  });
  await mount(openStore(c), v.node);
  await until(() => v.get() === 'api Sam', 'the name');
  const before = drawn;
  const changed = (cursor: number, data: Record<string, unknown>) =>
    c.emit({ topic: 'agents', type: 'agent.changed', cursor, agent: 'a2', data });
  changed(2, { ...api, founder_unread: 3 });
  sam = { ...sam, waits: 2 };
  c.gap();
  await until(() => c.count('people.list') === 2, 'the people read again');
  await sleep(20);
  expect(drawn).toBe(before);
  changed(3, { ...api, name: 'server' });
  await until(() => v.get() === 'server Sam', 'the new name');
});

it('a name drawn after the people list failed reads it again', async () => {
  let fail = true;
  const c = stubClient((m) => {
    if (m === 'people.list' && fail) throw new Error('refused');
    return m === 'people.list' ? { people: [{ key: 'p1', display_name: 'Sam', handle: 'sam', waits: 0 }] } : { agents: [], cursor: 1 };
  });
  const out: { current: string | undefined } = { current: undefined };
  let more: () => void = () => {};
  const Name = ({ into }: { into: { current: string | undefined } }) => {
    into.current = useNameOf()('p1');
    return null;
  };
  const Both = () => {
    const [second, setSecond] = useState(false);
    more = () => setSecond(true);
    return (
      <>
        <Name into={{ current: undefined }} />
        {second && <Name into={out} />}
      </>
    );
  };
  await mount(openStore(c), <Both />);
  await until(() => c.count('people.list') === 1, 'the failed read');
  await sleep(50);
  expect(c.count('people.list')).toBe(1);
  fail = false;
  await act(async () => more());
  await until(() => out.current === 'Sam', 'the name after the second name drew', 300);
});
