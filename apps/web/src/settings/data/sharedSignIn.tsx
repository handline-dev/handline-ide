// This Mac's one Handline sign-in, held above the screens that start it (the Account card, the alert in the bell and beside it), so a
// wait outlives the list that closed on its press.
import { createContext, useContext, type ReactNode } from 'react';
import { useMasterSignIn } from '#src/settings/data/signIn.ts';

const Shared = createContext<ReturnType<typeof useMasterSignIn> | null>(null);

export function SignInHost({ children }: { children: ReactNode }) {
  const signin = useMasterSignIn();
  return <Shared.Provider value={signin}>{children}</Shared.Provider>;
}

/** Null outside the app (the gallery, a screen's test). */
export const useSharedSignIn = () => useContext(Shared);
