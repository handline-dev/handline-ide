import { act } from 'react';
import { afterEach, expect, it, vi } from 'vitest';
import { useOpenedPage, useTellView, type PhoneView } from '#src/index.ts';
import { mount, openStore, Probe, stubClient, unmount } from '#test/harness.tsx';

afterEach(() => {
  vi.useRealTimers();
  return unmount();
});

const VIEW: PhoneView = { width: 393, height: 852, touch: true };
type Used = { current: (() => void) | undefined };
const DIRECT = true;
const RELAYED = false;
const useDirect = () => useTellView(VIEW, DIRECT);
const useRelayed = () => useTellView(VIEW, RELAYED);
const views = (c: ReturnType<typeof stubClient>) => c.calls.filter((x) => x.method === 'webtab.view').map((x) => x.params);

it('tells its view while direct, the use at most every thirty seconds, and stops when the relay takes over', async () => {
  vi.useFakeTimers({ toFake: ['Date'] });
  const c = stubClient();
  const out: Used = { current: undefined };
  await mount(openStore(c), <Probe use={useDirect} out={out} />);
  expect(views(c)).toMatchObject([{ width: 393, height: 852, touch: true }]);
  expect(views(c)[0]).not.toHaveProperty('used');
  await act(async () => out.current!());
  await act(async () => out.current!());
  expect(views(c)).toHaveLength(2);
  expect(views(c)[1]).toMatchObject({ width: 393, used: expect.any(Number) });
  vi.setSystemTime(Date.now() + 31_000);
  await act(async () => out.current!());
  expect(views(c)).toHaveLength(3);
  c.reconnect();
  expect(views(c)).toHaveLength(4);
  expect(views(c)[3]).toHaveProperty('used');
  await unmount();
  expect(views(c).at(-1)).toMatchObject({ stop: true });
});

it('tells nothing over the relay', async () => {
  const c = stubClient();
  const out: Used = { current: undefined };
  await mount(openStore(c), <Probe use={useRelayed} out={out} />);
  await act(async () => out.current!());
  expect(views(c)).toEqual([]);
});

it('holds the page the daemon said an agent opened at its size, until dismissed', async () => {
  const c = stubClient();
  const out: { current: ReturnType<typeof useOpenedPage> | undefined } = { current: undefined };
  await mount(openStore(c), <Probe use={useOpenedPage} out={out} />);
  expect(out.current!.page).toBeNull();
  await act(async () => c.webTab.emit({ kind: 'webtab_page', agent: 'gp.ann', tab: 'w1' }));
  expect(out.current!.page).toEqual({ agent: 'gp.ann', tab: 'w1' });
  await act(async () => out.current!.dismiss());
  expect(out.current!.page).toBeNull();
});
