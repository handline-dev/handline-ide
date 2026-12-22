// The master's sign-in for Connect a device and Add person: in the desktop app, through the system browser and the shell's loopback
// listener, so no code shows; in a browser or on a phone, a device code.
import { useSignIn, type BrowserCode, type Provider } from '@handline/app-data';
import { shell } from '#src/shell.ts';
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

export function useMasterSignIn() {
  return useSignIn(shell()?.browserSignIn ? { browserCode, cancelBrowser: async () => void (await shell()?.browserSignInCancel?.()) } : {});
}
