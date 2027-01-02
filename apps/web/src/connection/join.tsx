// Join with a link: the link and Join. A pairing link joins and lands on that cluster's own page; an invite link opens its page in the browser.

import { useKept } from '@handline/app-react';
import { useState, type ChangeEvent, type SubmitEvent } from 'react';
import { shell } from '#src/shell.ts';
import { ExternalLink, Laptop, Link2, LogOut, Mail } from 'lucide-react';
import { toast } from '#src/ui/toast.tsx';
import { Refused } from '#src/ui/toastFailed.ts';
import { useAction } from '#src/ui/Button.tsx';
import { Input } from '#src/ui/Field.tsx';
import { FailureCard } from '#src/ui/FailureCard.tsx';
import { confirmAt } from '#src/ui/confirmAt.tsx';
import { openModal } from '#src/ui/modal.tsx';
import { StepModal } from '#src/ui/StepModal.tsx';
import { openTeamLink } from '#src/onboarding/data/firstRun.ts';
import { landJoined } from '#src/onboarding/landJoined.ts';

/** Join with a link; `link` given (a link the app was opened with) is filled in, and joins only once the person presses Join. */
export function joinWithLink(link?: string): Promise<void> {
  return openModal<boolean>((close) => <JoinFlow link={link ?? ''} close={() => close(true)} />).then(() => undefined);
}

/** A person invite (https://handline.dev/join/<ticket>): accepted in the browser, never in the app; a pairing link joins from here. */
const isInvite = (link: string) => /^https?:\/\/[^/]+\/join\/[^/?#]+(?:#.*)?$/.test(link.trim());

/** The cluster and role an invite link names in its fragment (display only: the ticket decides the cluster). */
const inviteOf = (link: string) => {
  const q = new URLSearchParams(link.trim().split('#')[1] ?? '');
  const role = q.get('role');
  return { cluster: q.get('cluster'), role: role === 'owner' ? 'Owner' : role === 'member' ? 'Member' : null };
};

/** Before a link is typed: the two kinds it takes, and where each comes from. */
function WhichLink() {
  const kinds = [
    { Icon: Laptop, name: 'Device link', from: 'From Connect a device on your other Mac' }, // copy-ok: the agreed design's words
    { Icon: Mail, name: 'Invite link', from: 'From the person who invited you' },
  ];
  return (
    <ul className="flex flex-col gap-1.5 text-xs text-muted">
      {kinds.map(({ Icon, name, from }) => (
        <li key={name} className="flex items-center gap-1.5">
          <Icon size={12} className="shrink-0" />
          <span className="font-medium text-fg">{name}</span>
          <span>{from}</span>
        </li>
      ))}
    </ul>
  );
}

/** Under the field: what the typed link does, and before one is, which links it takes. */
function LinkKind({ link }: { link: string }) {
  if (!link.trim()) return <WhichLink />;
  if (!isInvite(link))
    return (
      <span className="flex items-center gap-1.5 text-xs text-muted">
        <Laptop size={12} />
        Adds this Mac to a team
      </span>
    );
  const { cluster, role } = inviteOf(link);
  return (
    <span className="flex items-center gap-1.5 text-xs text-muted">
      <Mail size={12} />
      <span>
        Invite
        {cluster && (
          <>
            {' '}
            to <b className="font-semibold text-fg">{cluster}</b>
          </>
        )}
        {role && ` · ${role}`}
      </span>
    </span>
  );
}

const FAILED_LINE = "Couldn't add this Mac. The link may have expired."; // copy-ok: the agreed design's error line
// What the shell says for a join that failed for another reason than an expired link (cluster-failure.ts), each with its own line.
const FAILED_LINES: Record<string, string> = {
  'Not a connect link': "That isn't a connect link.", // copy-ok: one line per failure, the agreed card
  'Team unavailable': "Couldn't reach the other Mac.", // copy-ok: one line per failure, the agreed card
  'The team did not open': 'The team did not open',
};

function JoinFlow({ link: given, close }: { link: string; close: () => void }) {
  const landOn = (c: { id: string; name: string }) => {
    close();
    landJoined(c);
  };
  const [link, setLink] = useKept('join:link', given);
  const [failure, setFailure] = useState<string | null>(null);
  const call = useAction();
  const invite = isInvite(link);
  const join = () => {
    const typed = link.trim();
    if (!typed) return;
    if (isInvite(typed)) {
      const ticket = typed.split('#')[0].split('/join/')[1];
      void call.go(async () => {
        const api = shell();
        const s = await api?.accountSignIn?.(ticket);
        if (!s?.ok) throw new Refused(s?.code === 'signing_out' ? 'Last sign-out not finished' : 'Sign-in did not finish');
        if (!s.joined) {
          setFailure('The team did not open');
          return;
        }
        const t = await api?.accountOpenTeam?.(s.joined);
        if (!t?.ok) throw new Refused('The team did not open');
        const team = { id: t.id, name: inviteOf(typed).cluster ?? 'Team' };
        if (t.status === 'approval') {
          close();
          openTeamLink(team, { approval: t });
          return;
        }
        if (t.status === 'offline') toast(`${team.name} offline`);
        landOn(team);
      });
      return;
    }
    setFailure(null);
    void call.go(async () => {
      const r = await shell()?.joinCluster?.({ link: typed });
      if (!r) throw new Error('only the desktop app joins with a link');
      if (!r.ok) {
        setFailure(r.message);
        return;
      }
      landOn(r);
    });
  };
  const edit = (e: ChangeEvent<HTMLInputElement>) => {
    setLink(e.target.value);
    setFailure(null);
  };
  const submit = (e: SubmitEvent<HTMLFormElement>) => {
    e.preventDefault();
    join();
  };
  return (
    <StepModal
      title="Join with a link"
      size="md"
      onClose={close}
      step={0}
      steps={[
        {
          body: (
            <form onSubmit={submit} className="flex flex-col gap-3 pb-1">
              <span className="relative flex items-center">
                <Link2 size={14} className="pointer-events-none absolute left-2 text-muted" />
                <Input
                  autoFocus
                  aria-label="Link"
                  placeholder="Paste an invite or device link"
                  className="pl-7"
                  value={link}
                  onChange={edit}
                />
              </span>
              <LinkKind link={link} />
              {failure !== null && <FailureCard failure={{ line: FAILED_LINES[failure] ?? FAILED_LINE, details: failure }} />}
            </form>
          ),
          next: {
            label: invite ? 'Sign in with browser' : failure !== null ? 'Try again' : 'Join',
            icon: invite ? <ExternalLink /> : undefined,
            onClick: join,
            disabled: !link.trim(),
            busy: call.busy,
          },
        },
      ]}
    />
  );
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
