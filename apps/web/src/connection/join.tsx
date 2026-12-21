// Join with a link: the link and Join; an invite (opened from its page, or pasted) shows its cluster, who invites and the role, then Sign in,
// the name and Join, or Not now (the invite stays) or Decline invite. Joined, it lands on that cluster's own page.

import { useKept } from '@handline/app-react';
import { useEffect, useRef, useState, type SubmitEvent } from 'react';
import { shell } from '#src/shell.ts';
import { KeyRound, LogOut } from 'lucide-react';
import { HERE, lightDevice } from '#src/settings/data/litDevice.ts';
import { openSettings } from '#src/settings/open.ts';
import { spaceOf } from '#src/connection/clusters.tsx';
import { goPage } from '#src/layout/openTab.tsx';
import { joining } from '#src/onboarding/data/progress.ts';
import { Button } from '#src/ui/Button.tsx';
import { toast } from '#src/ui/toast.tsx';
import { Refused, toastFailed } from '#src/ui/toastFailed.ts';
import { useAction } from '#src/ui/Button.tsx';
import { Field, Input } from '#src/ui/Field.tsx';
import { PersonPreview } from '#src/settings/PersonFace.tsx';
import { SignInButtons, type Provider } from '#src/settings/SignInButtons.tsx';
import { handlePreview, nameFromEmail } from '@handline/app-core/devices';
import { confirmAt } from '#src/ui/confirmAt.tsx';
import { openModal } from '#src/ui/modal.tsx';
import { StepModal } from '#src/ui/StepModal.tsx';

/** Join with a link; `link` given (a link the app was opened with) is filled in, and joins only once the person presses Join. */
export function joinWithLink(link?: string): Promise<void> {
  // The first screen waits behind the invite: one opened from a link goes straight to it, with no own-board setup first.
  joining({ open: true });
  return openModal<boolean>((close) => <JoinFlow link={link ?? ''} close={() => close(true)} />).then(() => joining({ open: false }));
}

/** A person invite (https://handline.dev/join/<ticket>), which signs in and names its person before the join; a pairing link does not. */
const isInvite = (link: string) => /^https?:\/\/[^/]+\/join\/[^/?#]+(?:#.*)?$/.test(link.trim());

/** What an invite link says of itself, from its fragment (display only: the ticket decides the cluster). */
const inviteFacts = (link: string) => {
  const q = new URLSearchParams(link.trim().split('#')[1] ?? '');
  const role = q.get('role');
  return {
    cluster: q.get('cluster'),
    from: q.get('from'),
    line: [
      q.get('from') && `Invited by ${q.get('from')}`,
      (role === 'owner' || role === 'member') && (role === 'owner' ? 'Owner' : 'Member'),
    ]
      .filter(Boolean)
      .join(' · '),
  };
};

/** What the join does: a person invite joins its cluster; a pairing link, which does not carry its cluster's name, adds this Mac. */
const titleOf = (link: string, step: number, cluster: string | null) =>
  step > 0 && cluster ? `Join ${cluster}` : link.trim() && !isInvite(link) ? 'Add this Mac to a cluster' : 'Join with a link';

function JoinFlow({ link: given, close }: { link: string; close: () => void }) {
  const landOn = (c: { id: string; name: string }) => {
    close();
    joining({ open: false, joined: true });
    if (!c.id) {
      // The own home's join loads the page again, and the shell says it on the new one.
      openSettings({ section: 'devices', cluster: c.id });
      lightDevice(HERE);
      return;
    }
    toast(`Joined ${c.name}`);
    goPage(spaceOf(c.id, 'welcome'), c.name);
  };
  const [link, setLink] = useKept('join:link', given);
  const [step, setStep] = useKept('join:step', isInvite(given) ? 1 : 0);
  useClipboardInvite(!given, (v) => setLink((l) => l || v));
  const [name, setName] = useKept('join:name', '');
  const call = useAction();
  const signin = useInviteSignIn(link, step === 1, (email) => {
    setName(nameFromEmail(email));
    setStep(2);
  });
  const typed = name.trim();
  const join = () => {
    if (!link.trim() || (step === 2 && !typed)) return;
    if (step === 0 && isInvite(link)) return setStep(1);
    void call.go(async () => {
      const r = await shell()?.joinCluster?.({ link: link.trim(), ...(step === 2 ? { name: typed } : {}) });
      if (!r) throw new Error('only the desktop app joins with a link');
      if (!r.ok) throw new Refused(r.message);
      landOn(r);
    });
  };
  const submit = (e: SubmitEvent<HTMLFormElement>) => {
    e.preventDefault();
    join();
  };
  const facts = inviteFacts(link);
  // A pasted invite turns into the invite itself at once.
  const paste = (v: string) => {
    setLink(v);
    if (isInvite(v)) setStep(1);
  };
  // Declining after the sign-in also drops the sign-in this Mac kept for the invite.
  const decline = () => {
    if (step > 0) void shell()?.inviteDecline?.(link.trim());
    close();
  };
  return (
    <StepModal
      title={titleOf(link, step, facts.cluster)}
      description={step > 0 && facts.line ? facts.line : undefined}
      size="md"
      onClose={close}
      step={step}
      steps={[
        {
          body: (
            <form onSubmit={submit} className="flex flex-col gap-3 pb-1">
              <Field label="Invite link">
                <Input autoFocus value={link} onChange={(e) => paste(e.target.value)} />
              </Field>
            </form>
          ),
          next: { label: 'Join', onClick: join, disabled: !link.trim(), busy: call.busy },
        },
        {
          body: (
            <div className="flex flex-col gap-3 pb-1">
              {facts.from && (
                <span className="flex items-center gap-1.5 text-xs text-muted">
                  <KeyRound size={12} />
                  {facts.from} sees the name and email you sign in with {/* copy-ok: the approved join design's words */}
                </span>
              )}
              <SignInButtons code={null} url={null} signIn={signin.go} waiting={signin.waiting} />
              <span className="flex items-center justify-between pt-2">
                <Button variant="ghost" onClick={close}>
                  Not now
                </Button>
                <button type="button" onClick={decline} className="text-xs text-muted hover:text-fg">
                  Decline invite
                </button>
              </span>
            </div>
          ),
        },
        {
          body: (
            <form onSubmit={submit} className="flex flex-col gap-3 pb-1">
              <Field label="Your name">
                <Input autoFocus value={name} maxLength={64} onChange={(e) => setName(e.target.value)} />
              </Field>
              {typed && <PersonPreview name={typed} handle={handlePreview(typed)} />}
            </form>
          ),
          back: { label: 'Decline', onClick: decline, disabled: call.busy },
          next: { label: 'Join', onClick: join, disabled: !typed, busy: call.busy },
        },
      ]}
    />
  );
}

/** On opening with no link, an invite link already copied fills the field. */
function useClipboardInvite(on: boolean, found: (link: string) => void) {
  const fill = useRef(found);
  useEffect(() => void (fill.current = found));
  useEffect(() => {
    if (!on) return;
    void navigator.clipboard
      ?.readText()
      .then((t) => isInvite(t) && fill.current(t.trim()))
      .catch(() => {}); // the clipboard refused (no permission or focus): the field stays empty to paste in
  }, [on]);
}

/** An invite's sign-in: on showing, the one this Mac kept for the link already (the sheet closed after it), else the provider pressed. */
function useInviteSignIn(link: string, showing: boolean, signedIn: (email: string) => void) {
  const [waiting, setWaiting] = useState<Provider | null>(null);
  const done = useRef(signedIn);
  useEffect(() => void (done.current = signedIn));
  const live = useRef(true);
  useEffect(() => {
    live.current = true;
    return () => void (live.current = false);
  }, []);
  useEffect(() => {
    if (!showing) return;
    void shell()
      ?.inviteSignIn?.({ link: link.trim() })
      .then((r) => {
        if (!live.current) return;
        if (r.ok && r.email) done.current(r.email);
        else if (!r.ok) toast(new Refused(r.message).message, { tone: 'warning' });
      })
      .catch((e: unknown) => toastFailed('Not signed in', e));
  }, [showing, link]);
  const go = (provider: Provider) => {
    setWaiting(provider);
    void (async () => {
      const r = await shell()
        ?.inviteSignIn?.({ link: link.trim(), provider })
        .catch((e: unknown) => void toastFailed('Not signed in', e));
      if (!live.current) return;
      setWaiting(null);
      if (r && !r.ok) toast(new Refused(r.message).message, { tone: 'warning' });
      else if (r) done.current(r.email);
    })();
  };
  return { waiting, go };
}

/** Asks, then has this Mac leave cluster `id` ('' for the one its own home joined). */
export const leaveCluster = (anchor: HTMLElement, id: string, name: string) =>
  confirmAt(anchor, {
    title: `Leave ${name}?`,
    message: id ? `Stops running ${name}'s agents here` : `Back to this Mac's own board`,
    confirmText: 'Leave',
    icon: <LogOut />,
    danger: true,
    run: async () => {
      const r = await shell()?.leaveCluster?.(id);
      if (r && !r.ok) throw new Refused(r.message);
    },
  });
