// The master's sign-in for Connect a device and Add person: in the desktop app, through the system browser and the shell's loopback
// listener, so no code shows; in a browser or on a phone, a device code.
import { useSignIn, type BrowserCode, type Provider } from '@handline/app-data';
import { shell } from '#src/shell.ts';
import { Refused } from '#src/ui/toastFailed.ts';

const browserCode = async (p: Provider): Promise<BrowserCode> => {
  const r = await shell()!.browserSignIn!(p);
  if (!r.ok) throw new Refused(r.message);
  return { code: r.code, verifier: r.verifier };
};

export function useMasterSignIn() {
  return useSignIn(shell()?.browserSignIn ? { browserCode } : {});
}
