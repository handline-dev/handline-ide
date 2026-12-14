// The master's sign-in through a shell's browser: the provider pressed gets a code, which signin.start takes; no device code shows.
import { act } from 'react';
import { afterEach, expect, it } from 'vitest';
import { useSignIn, type Provider } from '#src/index.ts';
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
  const v = probe(() =>
    useSignIn({
      browserCode: async (p) => {
        asked.push(p);
        return 'one-time';
      },
    }),
  );
  await mount(openStore(c), v.node);
  await until(() => v.get().state === 'out', 'signed out');
  await act(() => v.get().signIn('github'));
  await until(() => v.get().state === 'in', 'signed in');
  expect(asked).toEqual(['github']);
  expect(c.calls.find((x) => x.method === 'signin.start')?.params).toEqual({ code: 'one-time' });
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
