import { act, useState } from 'react';
import { afterEach, expect, it } from 'vitest';
import { useTellOffice } from '#src/index.ts';
import { mount, openStore, sleep, stubClient, unmount, until } from '#test/harness.tsx';

afterEach(unmount);

it('tells the office once it settles and again on a new connection, and null only on a connection that told one', async () => {
  const c = stubClient();
  let show: (w: string | null | undefined) => void = () => {};
  function Shown() {
    const [w, setW] = useState<string | null | undefined>(undefined);
    show = setW;
    useTellOffice(w);
    return null;
  }
  const told = () => c.calls.filter((x) => x.method === 'presence.office').map((x) => x.params.workspace);
  await mount(openStore(c), <Shown />);
  await sleep(600);
  expect(told()).toEqual([]);
  await act(async () => show(null));
  await sleep(600);
  expect(told()).toEqual([]);
  await act(async () => show('w1'));
  await act(async () => show('w2'));
  await until(() => told().length, 'the office told');
  await sleep(600);
  expect(told()).toEqual(['w2']);
  c.reconnect();
  expect(told()).toEqual(['w2', 'w2']);
  await act(async () => show(null));
  await until(() => told().length === 3, 'none told');
  expect(told().at(-1)).toBeNull();
  c.reconnect();
  expect(told()).toHaveLength(3);
});
