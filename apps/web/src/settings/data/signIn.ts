// The master's sign-in for Connect a device and Add person: in the desktop app, through the system browser and the shell's loopback
// listener, so no code shows; in a browser or on a phone, a device code.
import { useEffect } from 'react';
import { useGithub, useRead, useSignIn, type BrowserCode, type Provider } from '@handline/app-data';
import { useHello, useMe } from '@handline/app-react';
import { shell } from '#src/shell.ts';
import { toast } from '#src/ui/toast.tsx';
import { Refused } from '#src/ui/toastFailed.ts';

const browserCode = async (p: Provider): Promise<BrowserCode> => {
  const r = await shell()!.browserSignIn!(p);
  if (!r.ok) throw new Refused(r.message);
  const code = r.code;
  const finish = (ok: boolean) =>
    void shell()!
      .browserSignInDone?.({ code, ok })
      .catch(() => {
        // A finish that does not reach the shell only leaves the browser on its wait, which ends by itself on the error page.
      });
  return { code, verifier: r.verifier, finish };
};

// Takes the last failure's toast away; signing in again does, from whichever screen.
let dismissFailure = () => {};

/** The sign-in, with its failure on a toast that stays: the person is in the browser when it happens. */
export function useMasterSignIn() {
  const signin = useSignIn(
    shell()?.browserSignIn ? { browserCode, cancelBrowser: async () => void (await shell()?.browserSignInCancel?.()) } : {},
  );
  useEffect(() => {
    if (signin.error) dismissFailure = toast(signin.error, { tone: 'warning', ms: null });
  }, [signin.error]);
  const signIn = (p?: Provider) => {
    dismissFailure();
    return signin.signIn(p);
  };
  return { ...signin, signIn };
}

/** The Handline sign-in the account server no longer takes (ended, or the account suspended), null while it does. Owner only. */
export function useRefusedSignIn() {
  const owner = useHello()?.role !== 'member';
  const status = useRead('signin.status', {}, { enabled: owner }).data;
  if (!status?.reason) return null;
  const email = typeof status.email === 'string' ? status.email : null;
  const provider: Provider | null = status.provider === 'google' || status.provider === 'github' ? status.provider : null;
  return { reason: status.reason, email, provider };
}

/** Whether Settings > Account has a sign-in to mend: the Handline one, or your GitHub on a device. */
export function useAccountSignInEnded() {
  const me = useMe();
  const handline = useRefusedSignIn();
  const github = useGithub().data?.connections.some((c) => c.person === me && c.reason === 'ended' && c.state !== 'disconnecting');
  return !!handline || !!github;
}
