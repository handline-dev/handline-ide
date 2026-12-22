// Settings > People, your own row: the You badge and ring, the Handline account you signed in with under your name, and Sign out
// (an owner) or Leave (a member); signed out, Sign in with Google or GitHub, the same sign-in as Connect a device.
import { Ellipsis, LogOut, Plus, Shirt, X } from 'lucide-react';
import { useWrite } from '@handline/app-data';
import { Button } from '#src/ui/Button.tsx';
import { Spinner } from '#src/ui/Loading.tsx';
import { IconButton } from '#src/ui/IconButton.tsx';
import { confirm } from '#src/ui/modal.tsx';
import { Menu, MenuItem } from '#src/ui/Menu.tsx';
import { openPairSheet } from '#src/settings/PairSheet.tsx';
import { editLook, useLook, useSetLook } from '#src/town/mode.tsx';
import { PersonFace, YouBadge } from '#src/settings/PersonFace.tsx';
import { GitHubMark, GoogleMark } from '#src/settings/SignInButtons.tsx';
import { useMasterSignIn } from '#src/settings/data/signIn.ts';
import { useClusterName } from '#src/connection/clusters.tsx';
import type { PersonRow, usePeopleWrites } from '#src/settings/data/people.ts';
import { uuid } from '#src/ui/uuid.ts';

const MARK = 'inline-flex size-3.5 shrink-0';
// The devices and actions columns with the gap between them (w-28 + gap-3 + w-56), so Owner stays where it is on the other rows.
const WIDE = 'flex w-56 @2xl:w-87 shrink-0 items-center justify-end gap-1';

/** Under your name: the provider's mark and the email, or that you are not signed in. */
function AccountLine({ p }: { p: PersonRow }) {
  if (!p.account) return <span className="truncate text-xs text-muted">Not signed in · this network only</span>;
  return (
    <span className="flex min-w-0 items-center gap-1.5 text-xs text-muted">
      {p.account.provider && <span className={MARK}>{p.account.provider === 'github' ? <GitHubMark /> : <GoogleMark />}</span>}
      <span className="truncate">{p.account.email}</span>
    </span>
  );
}

function useSignOut(email: string) {
  const out = useWrite('signin.out');
  return () =>
    void confirm({
      title: `Sign out ${email}?`,
      message: (
        <ul className="list-disc pl-5">
          <li>{'Phones and devices on other networks disconnect' /* copy-ok: the approved design's words */}</li>
          <li>{"People who joined by invite can't reach the cluster" /* copy-ok: the approved design's words */}</li>
          <li>{'Agents, tasks and AI accounts keep running here' /* copy-ok: the approved design's words */}</li>
          <li>{'Another account starts a new cluster online: devices join again' /* copy-ok: the approved design's words */}</li>
        </ul>
      ),
      confirmText: 'Sign out',
      danger: true,
      icon: <LogOut />,
      run: () => out.mutateAsync({ request_id: uuid() }),
    });
}

function useLeave() {
  const leave = useWrite('person.leave');
  const cluster = useClusterName()?.name || 'the cluster';
  return () =>
    void confirm({
      title: `Leave ${cluster}?`,
      confirmText: 'Leave',
      danger: true,
      icon: <LogOut />,
      run: () => leave.mutateAsync({ request_id: uuid() }),
    });
}

function SignIn() {
  const signin = useMasterSignIn();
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
  return (
    <span className="flex items-center gap-1">
      <Button size="sm" icon={<GoogleMark />} onClick={() => void signin.signIn('google')}>
        Sign in
      </Button>
      <Button size="sm" icon={<GitHubMark />} onClick={() => void signin.signIn('github')}>
        Sign in
      </Button>
    </span>
  );
}

export function OwnPersonLine({
  p,
  row,
  cols,
  role,
  info,
  w,
}: {
  p: PersonRow;
  row: string;
  /** The list's column classes, so your row lines up with the others. */
  cols: { role: string; info: string; actions: string; handle: string };
  role: string;
  info: string;
  w: ReturnType<typeof usePeopleWrites>;
}) {
  const look = useLook();
  const setLook = useSetLook();
  const nameAndLook = () =>
    void editLook({ title: 'Name and look', look, founder: true, save: setLook, name: { value: p.display_name, save: w.rename } });
  const signOut = useSignOut(p.account?.email ?? '');
  const leave = useLeave();
  const owner = p.role === 'owner';
  return (
    <li className={row}>
      <span className="flex min-w-0 flex-1 items-center gap-2">
        <PersonFace name={p.display_name} you here={p.here} />
        <span className="flex min-w-0 flex-col">
          <span className="flex min-w-0 items-center gap-2">
            <span className="truncate font-medium">{p.display_name}</span>
            {p.handle && <span className={cols.handle}>@{p.handle}</span>}
            <YouBadge />
          </span>
          <AccountLine p={p} />
        </span>
      </span>
      <span className={cols.role}>{role}</span>
      {/* Signed out, the two Sign in buttons take the devices column too. */}
      {owner && !p.account ? null : <span className={cols.info}>{info}</span>}
      <span className={owner && !p.account ? WIDE : cols.actions}>
        {owner && !p.account && <SignIn />}
        <Button size="sm" variant="ghost" icon={<Plus />} onClick={() => void openPairSheet()}>
          Add my device
        </Button>
        <Menu
          align="end"
          trigger={
            <IconButton label="More for you">
              <Ellipsis size={16} />
            </IconButton>
          }
        >
          <MenuItem icon={<Shirt size={14} />} onClick={nameAndLook}>
            Name and look
          </MenuItem>
          {(!owner || p.account) && (
            <MenuItem icon={<LogOut size={14} />} onClick={owner ? signOut : leave}>
              {owner ? 'Sign out' : 'Leave'}
            </MenuItem>
          )}
        </Menu>
      </span>
    </li>
  );
}
