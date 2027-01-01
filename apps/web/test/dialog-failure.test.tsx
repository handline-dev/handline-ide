import { act } from 'react';
import { createRoot } from 'react-dom/client';
import { afterEach, describe, expect, it } from 'vitest';
import { Store } from '@handline/app-core/shared';
import { DataProvider, makeQueryClient, useWrite } from '@handline/app-data';
import { DaemonProvider } from '@handline/app-react';
import { METHODS, RpcError, type DaemonClient } from '@handline/client';
import { eachOf } from '#src/settings/DeviceControls.tsx';
import type { DeviceRow } from '#src/settings/data/devices.ts';
import { useAction } from '#src/ui/Button.tsx';
import { confirm, ModalFrame, ModalHost, openModal } from '#src/ui/modal.tsx';
import { StoreToasts, ToastHost } from '#src/ui/toast.tsx';

afterEach(() => (document.body.innerHTML = ''));
const flush = () => act(async () => new Promise((r) => setTimeout(r, 20)));
const press = (text: string) => act(async () => [...document.querySelectorAll('button')].find((b) => b.textContent === text)!.click());

// A new error for every call, as the client makes them.
const refused = () => new RpcError('refused', 'Not allowed here', { reason: 'Not allowed here', gate: 'state' });
const busy = () => new RpcError('daemon_busy', 'busy', {});

function daemon(failure: () => Error) {
  const client = {
    call: () => Promise.reject(failure()),
    onEvent: () => () => {},
    onGap: () => () => {},
    onResume: () => () => {},
    onState: () => () => {},
    webTab: { add: () => () => {} },
    subscribe: async () => {},
    hello: null,
  } as unknown as DaemonClient;
  const store = new Store(client);
  store.served = new Set(Object.keys(METHODS));
  return store;
}

async function screen(store: Store, writer: () => null) {
  const Writer = writer;
  const box = document.createElement('div');
  document.body.append(box);
  const root = createRoot(box);
  await act(async () =>
    root.render(
      <DaemonProvider store={store} connect={false}>
        <DataProvider daemonId="d1" client={makeQueryClient()}>
          <Writer />
          <StoreToasts />
          <ModalHost />
          <ToastHost />
        </DataProvider>
      </DaemonProvider>,
    ),
  );
  return root;
}

const card = () => document.querySelector('[role=alert]')?.textContent;
const toasts = () => document.querySelector('[role=status]')!.textContent;
const closeButton = () => document.querySelector<HTMLButtonElement>('[aria-label="Dismiss"]');
const dismiss = () => act(async () => closeButton()?.click());

/** Confirms a window whose call is `run` and waits for its answer. */
async function confirmAndFail(run: () => Promise<unknown>) {
  await act(async () => void confirm({ title: 'Sure', run }));
  await flush();
  await press('Confirm');
  await flush();
}

describe('a write that fails in a dialog', () => {
  it.each([
    ['refused', refused, 'Not allowed here'],
    ['busy', busy, 'Busy'],
  ])('%s: says it in the card and raises no toast', async (_, failure, line) => {
    const store = daemon(failure);
    const notices: string[] = [];
    store.onNotice((n) => notices.push(n.text));
    let write!: () => Promise<unknown>;
    const root = await screen(store, () => {
      const w = useWrite('task.done');
      write = () => w.mutateAsync({ task: 7 });
      return null;
    });
    await confirmAndFail(() => write());
    expect(card()).toContain(line);
    expect(notices).toHaveLength(1); // the store was told, so it is the toast that stayed off
    expect(toasts()).toBe('');
    // The same write outside a dialog keeps its toast.
    await act(async () => void write().catch(() => {}));
    await flush();
    expect(toasts()).toContain("Couldn't");
    // The toast and the window are module state: leave neither for the next case.
    await dismiss();
    await press('Cancel');
    await flush();
    await act(async () => root.unmount());
  });

  it('every row of a bulk press failing on a busy daemon: the card alone', async () => {
    const store = daemon(busy);
    let write!: (r: DeviceRow) => Promise<unknown>;
    const root = await screen(store, () => {
      const w = useWrite('device.revoke', undefined, { inline: true });
      write = (r) => w.mutateAsync({ device: r.id });
      return null;
    });
    const rows = [{ id: 'one' }, { id: 'two' }] as DeviceRow[];
    await confirmAndFail(() => eachOf(rows, write, { what: 'removed', store }));
    expect(card()).toContain('Busy');
    // The count of what was done is its own news; no failure is said beside the card.
    expect(toasts()).not.toContain("Couldn't");
    await act(async () => root.unmount());
  });

  it('a window closed before its call fails: the toast stays, as there is no card left', async () => {
    const store = daemon(refused);
    let write!: () => Promise<unknown>;
    const root = await screen(store, () => {
      const w = useWrite('task.done');
      write = () => w.mutateAsync({ task: 7 });
      return null;
    });
    let fail!: () => void;
    let close!: () => void;
    const held = new Promise<void>((done) => (fail = done));
    const run = () => held.then(write);
    function Window() {
      const call = useAction({ inline: true });
      return <ModalFrame title="Sure" error={call.error} footer={<button onClick={() => void call.go(run)}>Go</button>} />;
    }
    const frame = (done: () => void) => {
      close = done;
      return <Window />;
    };
    await act(async () => void openModal<void>(frame));
    await flush();
    await press('Go');
    await act(async () => close());
    await act(async () => new Promise((r) => setTimeout(r, 400)));
    await act(async () => fail());
    await flush();
    expect(toasts()).toContain("Couldn't");
    await dismiss();
    await act(async () => root.unmount());
  });
});
