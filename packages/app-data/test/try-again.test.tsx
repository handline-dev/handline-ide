import { act } from 'react';
import { afterEach, expect, it } from 'vitest';
import { useWrite } from '#src/index.ts';
import { mount, openStore, probe, refuse, stubClient, unmount, until } from '#test/harness.tsx';

afterEach(unmount);

async function failing(method: 'person.remove' | 'person.rename' | 'person.set_role', error: unknown) {
  const store = openStore(stubClient(() => Promise.reject(error)));
  let retry: (() => void) | undefined = () => {};
  store.onNotice((n) => (retry = n.retry));
  const w = probe(() => useWrite(method));
  await mount(store, w.node);
  act(() => w.get().mutate({ person: 'p', name: 'n', role: 'member' } as never));
  await until(() => store.error !== null, 'the error line');
  return retry;
}

it('a refusal that will not change has no Try again, and a failure that may pass has one', async () => {
  expect(await failing('person.rename', refuse())).toBeUndefined();
  expect(await failing('person.rename', new Error('lost'))).toBeTypeOf('function');
});

it('a write that is one step of a longer action has no Try again, whatever failed', async () => {
  expect(await failing('person.remove', new Error('lost'))).toBeUndefined();
});

it('the same write pressed again with a new request id joins the first press', async () => {
  const stub = stubClient(() => new Promise(() => {}));
  const w = probe(() => useWrite('person.set_role'));
  await mount(openStore(stub), w.node);
  act(() => {
    w.get().mutate({ person: 'p', role: 'member', request_id: 'a' });
    w.get().mutate({ person: 'p', role: 'member', request_id: 'b' });
  });
  await until(() => stub.count('person.set_role') > 0, 'the call');
  expect(stub.count('person.set_role')).toBe(1);
});
