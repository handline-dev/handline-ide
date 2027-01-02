// Settings > Account's parts: the Handline account you signed in with under your name, Sign out (an owner) or Leave (a member); signed out,
// Sign in with Google or GitHub, the same sign-in as Connect a device.
import { Ellipsis, LogOut, X } from 'lucide-react';
import { useEffect, type ReactNode } from 'react';
import { useWrite, type Provider } from '@handline/app-data';
import { Button } from '#src/ui/Button.tsx';
import { IconButton } from '#src/ui/IconButton.tsx';
import { Menu, MenuItem } from '#src/ui/Menu.tsx';
import { Spinner } from '#src/ui/Loading.tsx';
import { confirm } from '#src/ui/modal.tsx';
import { GitHubMark, GoogleMark } from '#src/settings/SignInButtons.tsx';
import { useMasterSignIn } from '#src/settings/data/signIn.ts';
import { useClusterName } from '#src/connection/clusters.tsx';
import type { PersonRow } from '#src/settings/data/people.ts';
import { uuid } from '#src/ui/uuid.ts';
import { toast } from '#src/ui/toast.tsx';

const MARK = 'inline-flex size-3.5 shrink-0';
/** Under your name: the provider's mark and the email, or that you are not signed in. */
export function AccountLine({ p }: { p: PersonRow }) {
  if (!p.account) return <span className="truncate text-xs text-muted">Not signed in · this network only</span>;
  return (
    <span className="flex min-w-0 items-center gap-1.5 text-xs text-muted">
      {p.account.provider && <span className={MARK}>{p.account.provider === 'github' ? <GitHubMark /> : <GoogleMark />}</span>}
      <span className="truncate">{p.account.email}</span>
    </span>
  );
}

export function useSignOut(email: string) {
  const out = useWrite('signin.out');
  return () =>
    void confirm({
      title: `Sign out ${email}?`,
      message: (
        <ul className="list-disc pl-5">
          <li>{'Phones and devices on other networks disconnect' /* copy-ok: the approved design's words */}</li>
          <li>{"People who joined by invite can't reach the team" /* copy-ok: the approved design's words */}</li>
          <li>{'Agents, tasks and AI accounts keep running here' /* copy-ok: the approved design's words */}</li>
          <li>{'Another account starts a new team online: devices join again' /* copy-ok: the approved design's words */}</li>
        </ul>
      ),
      confirmText: 'Sign out',
      danger: true,
      icon: <LogOut />,
      run: () => out.mutateAsync({ request_id: uuid() }),
    });
}

export function useLeave() {
  const leave = useWrite('person.leave');
  const cluster = useClusterName()?.name || 'the team';
  return () =>
    void confirm({
      title: `Leave ${cluster}?`,
      confirmText: 'Leave',
      danger: true,
      icon: <LogOut />,
      run: () => leave.mutateAsync({ request_id: uuid() }),
    });
}

/** `again` signs an ended account in with its own provider, beside what else its card offers. */
export function SignIn({ again }: { again?: { provider: Provider | null; more: ReactNode } }) {
  const signin = useMasterSignIn();
  useEffect(() => {
    if (signin.error) toast(signin.error, { tone: 'warning' });
  }, [signin.error]);
  if (signin.waiting || signin.code)
    return (
      <span className="flex items-center gap-1" role="status">
        {signin.code && <code className="text-xs text-muted tabular-nums">{signin.code}</code>}
        <span className="flex items-center gap-1.5 text-xs text-muted">
          <Spinner size={12} />
          Waiting for your browser
        </span>
        <Button size="sm" icon={<X />} onClick={() => void signin.cancel()}>
          Cancel
        </Button>
      </span>
    );
  const own = again?.provider;
  if (own)
    return (
      <span className="flex items-center gap-2">
        <Button variant="primary" icon={own === 'github' ? <GitHubMark /> : <GoogleMark />} onClick={() => void signin.signIn(own)}>
          Sign in
        </Button>
        {again.more}
      </span>
    );
  return (
    <span className="flex items-center gap-1">
      <Button size="sm" icon={<GoogleMark />} onClick={() => void signin.signIn('google')}>
        Sign in
      </Button>
      <Button size="sm" icon={<GitHubMark />} onClick={() => void signin.signIn('github')}>
        Sign in
      </Button>
      {again?.more}
    </span>
  );
}

/** An ended sign-in's buttons: Sign in with its own provider, Sign out in the menu beside it. With no provider told, both Sign ins. */
export function SignInAgain({ provider, signOut }: { provider: unknown; signOut: () => void }) {
  const own = provider === 'google' || provider === 'github' ? provider : null;
  const more = (
    <Menu
      align="end"
      trigger={
        <IconButton label="More for you">
          <Ellipsis size={16} />
        </IconButton>
      }
    >
      <MenuItem icon={<LogOut size={14} />} onClick={signOut}>
        Sign out
      </MenuItem>
    </Menu>
  );
  return <SignIn again={{ provider: own, more }} />;
}
