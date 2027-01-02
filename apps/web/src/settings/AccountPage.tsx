/* eslint-disable handline/copy -- the owner-approved Settings design's words */
// Settings > You > Account: your face, name (the pencil edits it and your look), the Handline account you signed in with, and Sign out
// (an owner) or Leave (a member, in its menu); signed out, Not signed in and a small Sign in; a sign-in the server refuses says so, with
// Sign in and Sign out in its menu (suspended: Sign out only).
import { Ellipsis, LogOut, Pencil, TriangleAlert } from 'lucide-react';
import { IconButton } from '#src/ui/IconButton.tsx';
import { Menu, MenuItem } from '#src/ui/Menu.tsx';
import { Button } from '#src/ui/Button.tsx';
import { SettingsPage } from '#src/settings/SettingsPage.tsx';
import { PersonFace } from '#src/settings/PersonFace.tsx';
import { SignIn, SignInAgain, useLeave, useSignOut } from '#src/settings/AccountParts.tsx';
import { GitHubMark, GoogleMark } from '#src/settings/SignInButtons.tsx';
import { editLook, useLook, useSetLook } from '#src/town/mode.tsx';
import { usePeople, usePeopleWrites } from '#src/settings/data/people.ts';
import { useAlone } from '#src/settings/data/devices.ts';
import { useRefusedSignIn } from '#src/settings/data/signIn.ts';
import { YourGithub } from '#src/usage/GithubAccount.tsx';

export function AccountPage() {
  const { mine: p } = usePeople();
  const w = usePeopleWrites();
  const look = useLook();
  const setLook = useSetLook();
  const signOut = useSignOut(p?.account?.email ?? '');
  const leave = useLeave();
  const alone = useAlone();
  const refused = useRefusedSignIn();
  if (!p) return null;
  const owner = p.role === 'owner';
  const asUsual = owner && !refused;
  const edit = () =>
    void editLook({ title: 'Name and look', look, founder: true, save: setLook, name: { value: p.display_name, save: w.rename } });
  const provider = p.account?.provider;
  const signOutButton = (
    <Button icon={<LogOut />} onClick={signOut}>
      Sign out
    </Button>
  );
  return (
    <SettingsPage
      keep="settings-account"
      title="Account"
      about={alone ? 'Your name and where your agents push code.' : 'Who you are in this team and where your agents push code.'}
    >
      <div className={`flex items-center gap-4 rounded-xl border border-border bg-bg px-4 py-4 ${refused ? 'flex-wrap' : ''}`}>
        <PersonFace name={p.display_name} you here={p.here} />
        <span className={`flex flex-1 flex-col gap-1 ${refused ? 'min-w-60' : 'min-w-0'}`}>
          <span className="flex items-center gap-1 text-lg font-semibold text-fg">
            <span className="truncate">{p.display_name}</span>
            <IconButton label="Edit name and look" onClick={edit}>
              <Pencil size={14} />
            </IconButton>
          </span>
          <span className="flex min-w-0 items-center gap-1.5 text-sm text-muted">
            {refused ? (
              <>
                <TriangleAlert size={14} className="shrink-0 text-warning-text" />
                <span className="truncate">
                  <span className="text-warning-text">{refused.reason === 'suspended' ? 'Account suspended' : 'Sign-in ended'}</span>
                  {refused.email && ` · ${refused.email}`}
                </span>
              </>
            ) : p.account ? (
              <>
                <span className="inline-flex size-3.5 shrink-0">{provider === 'github' ? <GitHubMark /> : <GoogleMark />}</span>
                <span className="truncate">
                  Signed in with {provider === 'github' ? 'GitHub' : 'Google'} · {p.account.email}
                </span>
              </>
            ) : alone ? null : (
              'Not signed in'
            )}
          </span>
          {refused && <span className="text-xs text-muted">Phones and devices on other networks can't connect</span>}
        </span>
        {refused && (
          <span className="ml-auto flex items-center gap-2">
            {refused.reason === 'suspended' ? signOutButton : <SignInAgain provider={refused.provider ?? provider} signOut={signOut} />}
          </span>
        )}
        {asUsual && !p.account && !alone && <SignIn />}
        {asUsual && p.account && signOutButton}
        {!owner && (
          <Menu
            align="end"
            trigger={
              <IconButton label="More for you">
                <Ellipsis size={16} />
              </IconButton>
            }
          >
            <MenuItem icon={<LogOut size={14} />} onClick={leave}>
              Leave
            </MenuItem>
          </Menu>
        )}
      </div>
      <YourGithub />
    </SettingsPage>
  );
}
