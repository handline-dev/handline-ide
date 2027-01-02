// The master's sign-in through a shell's browser: the provider pressed gets a code and its verifier, which signin.start takes; no
// device code shows.
import { act } from 'react';
import { RpcError } from '@handline/client';
import { afterEach, expect, it } from 'vitest';
import { useSignIn, type Provider } from '#src/index.ts';
import { opened } from '#test/port.ts';
import { mount, openStore, probe, stubClient, unmount, until } from '#test/harness.tsx';

afterEach(unmount);

const status = (signed_in: boolean, error: string | null = null) => ({ signed_in, email: null, owner: true, pending: null, error });

it('a browser sign-in gives signin.start its code and reads signed in, with no code to show', async () => {
  let signedIn = false;
  const c = stubClient((m, p) => {
    if (m === 'signin.start') signedIn = p.code === 'one-time';
    return m === 'signin.status' || m === 'signin.start' ? status(signedIn) : {};
  });
  const asked: Provider[] = [];
  const finished: boolean[] = [];
  const v = probe(() =>
    useSignIn({
      browserCode: async (p) => {
        asked.push(p);
        return { code: 'one-time', verifier: 'v', finish: (ok) => finished.push(ok) };
      },
    }),
  );
  await mount(openStore(c), v.node);
  await until(() => v.get().state === 'out', 'signed out');
  await act(() => v.get().signIn('github'));
  await until(() => v.get().state === 'in', 'signed in');
  expect(asked).toEqual(['github']);
  expect(finished, 'the browser is told the code signed in').toEqual([true]);
  expect(c.calls.find((x) => x.method === 'signin.start')?.params).toEqual({ code: 'one-time', code_verifier: 'v' });
  expect(v.get().code).toBeNull();
  expect(v.get().waiting).toBeNull();
});

it('a browser sign-in the person did not finish says why and starts nothing at the master', async () => {
  const c = stubClient((m) => (m === 'signin.status' ? status(false) : {}));
  const v = probe(() =>
    useSignIn({
      browserCode: async () => {
        throw new Error('Not signed in');
      },
    }),
  );
  await mount(openStore(c), v.node);
  await until(() => v.get().state === 'out', 'signed out');
  await act(() => v.get().signIn('google'));
  await until(() => v.get().error === 'Not signed in', 'the reason');
  expect(c.calls.some((x) => x.method === 'signin.start')).toBe(false);
});

it('a browser code the master could not redeem shows the browser the error page and says why here', async () => {
  const signedIn = false;
  const c = stubClient((m) => (m === 'signin.start' ? status(signedIn, 'invalid_grant') : m === 'signin.status' ? status(signedIn) : {}));
  const finished: boolean[] = [];
  const v = probe(() => useSignIn({ browserCode: async () => ({ code: 'c', verifier: 'v', finish: (ok) => finished.push(ok) }) }));
  await mount(openStore(c), v.node);
  await until(() => v.get().state === 'out', 'signed out');
  await act(() => v.get().signIn('google'));
  await until(() => v.get().error === 'invalid_grant', 'the reason');
  expect(finished).toEqual([false]);
});

it("a refused signin.start is said once, as the screen's error, not by the store too", async () => {
  const c = stubClient((m) => {
    if (m === 'signin.start') throw new RpcError('refused', 'no more codes');
    return m === 'signin.status' ? status(false) : {};
  });
  const store = openStore(c);
  const notices: string[] = [];
  store.onNotice((n) => notices.push(n.text));
  const v = probe(() => useSignIn());
  await mount(store, v.node);
  await until(() => v.get().state === 'out', 'signed out');
  await act(() => v.get().signIn());
  await until(() => v.get().error === 'no more codes', 'the reason');
  expect(notices).toEqual([]);
});

it("with no browser sign-in of the app's own, the code's page opens outside the app", async () => {
  const verify_url = 'https://example.com/device';
  let asked = 0;
  const c = stubClient((m) => {
    if (m === 'signin.start')
      return { ...status(false), pending: { user_code: 'AB-12', verify_url, expires_at: new Date(Date.now() + 60_000).toISOString() } };
    return m === 'signin.status' ? status(asked++ > 0) : {};
  });
  const v = probe(() => useSignIn());
  await mount(openStore(c), v.node);
  await until(() => v.get().state === 'out', 'signed out');
  await act(() => v.get().signIn());
  expect(opened).toEqual([verify_url]);
  expect(v.get().state).toBe('in');
});

it('a device code that ends with the old sign-in still refused says it did not finish', async () => {
  const refused = { ...status(true), state: 'refused', reason: 'ended' };
  const c = stubClient((m) => {
    if (m === 'signin.start')
      return {
        ...refused,
        pending: { user_code: 'AB-12', verify_url: 'https://example.com/device', expires_at: new Date(Date.now() + 60_000).toISOString() },
      };
    return m === 'signin.status' ? refused : {};
  });
  const v = probe(() => useSignIn());
  await mount(openStore(c), v.node);
  await until(() => v.get().state === 'in', 'the refused sign-in');
  await act(() => v.get().signIn());
  await until(() => v.get().error === 'Handline sign-in did not finish', 'the failure');
});

it('a browser code that leaves the sign-in refused is not a sign-in', async () => {
  const refused = { ...status(true), state: 'refused', reason: 'ended' };
  const c = stubClient((m) => (m === 'signin.start' || m === 'signin.status' ? refused : {}));
  const finished: boolean[] = [];
  const v = probe(() => useSignIn({ browserCode: async () => ({ code: 'c', verifier: 'v', finish: (ok) => finished.push(ok) }) }));
  await mount(openStore(c), v.node);
  await until(() => v.get().state === 'in', 'the refused sign-in');
  await act(() => v.get().signIn('google'));
  await until(() => v.get().error === 'Handline sign-in failed', 'the failure');
  expect(finished).toEqual([false]);
});

it('Cancel on a browser sign-in ends the shell wait and leaves no error behind', async () => {
  const c = stubClient((m) => (m === 'signin.status' ? status(false) : {}));
  let release: (() => void) | undefined;
  let cancelled = 0;
  const v = probe(() =>
    useSignIn({
      browserCode: () =>
        new Promise((_, reject) => {
          release = () => reject(new Error('Not signed in'));
        }),
      cancelBrowser: async () => {
        cancelled += 1;
        release?.();
      },
    }),
  );
  await mount(openStore(c), v.node);
  await until(() => v.get().state === 'out', 'signed out');
  let asking: Promise<void> | undefined;
  await act(async () => {
    asking = v.get().signIn('google');
  });
  await until(() => v.get().waiting === 'google', 'waiting for the browser');
  await act(() => v.get().cancel());
  await asking;
  await until(() => v.get().waiting === null, 'back to the buttons');
  expect(cancelled).toBe(1);
  expect(v.get().waiting).toBeNull();
  expect(v.get().error).toBeNull();
});

it('Cancel on a device code asks the master to drop it', async () => {
  const c = stubClient((m) => (m === 'signin.status' ? status(false) : {}));
  const v = probe(() => useSignIn());
  await mount(openStore(c), v.node);
  await until(() => v.get().state === 'out', 'signed out');
  await act(() => v.get().cancel());
  expect(c.calls.some((x) => x.method === 'signin.cancel')).toBe(true);
});
