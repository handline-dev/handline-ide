// Join with a link: the link and Join. A pairing link joins and lands on that cluster's own page; an invite link opens its page in the browser.

import { useKept } from '@handline/app-react';
import { useState, type ChangeEvent, type SubmitEvent } from 'react';
import { shell } from '#src/shell.ts';
import { ChevronRight, CircleAlert, ExternalLink, Laptop, Link2, LogOut, Mail } from 'lucide-react';
import { HERE, lightDevice } from '#src/settings/data/litDevice.ts';
import { openSettings } from '#src/settings/open.ts';
import { spaceOf } from '#src/connection/clusters.tsx';
import { goPage } from '#src/layout/openTab.tsx';
import { toast } from '#src/ui/toast.tsx';
import { Refused } from '#src/ui/toastFailed.ts';
import { useAction } from '#src/ui/Button.tsx';
import { Input } from '#src/ui/Field.tsx';
import { confirmAt } from '#src/ui/confirmAt.tsx';
import { openModal } from '#src/ui/modal.tsx';
import { StepModal } from '#src/ui/StepModal.tsx';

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
    { Icon: Laptop, name: 'Device link', from: 'From Connect a device on Main' },
    { Icon: Mail, name: 'Invite link', from: 'From whoever invited you' },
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
        Adds this Mac to a cluster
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
  'Main computer unavailable': "Couldn't reach the other Mac.", // copy-ok: one line per failure, the agreed card
};

/** A join that failed: a soft red card above the buttons; Details shows the raw message. */
function JoinError({ line, details }: { line: string; details: string }) {
  const [open, setOpen] = useState(false);
  return (
    // eslint-disable-next-line actions/alert -- the agreed design's in-sheet error card, which keeps what was typed
    <div role="alert" className="flex flex-col gap-1 rounded-md border border-danger/30 bg-danger/10 px-3 py-2 text-sm text-danger">
      <span className="flex items-center gap-2">
        <CircleAlert size={14} className="shrink-0" />
        <span className="flex-1">{line}</span>
        <button type="button" onClick={() => setOpen(!open)} className="flex items-center gap-0.5 text-xs text-muted hover:text-fg">
          Details
          <ChevronRight size={12} className={open ? 'rotate-90' : ''} />
        </button>
      </span>
      {open && <span className="break-words pl-6 text-xs text-muted">{details}</span>}
    </div>
  );
}

function JoinFlow({ link: given, close }: { link: string; close: () => void }) {
  const landOn = (c: { id: string; name: string }) => {
    close();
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
  const [failure, setFailure] = useState<string | null>(null);
  const call = useAction();
  const invite = isInvite(link);
  const join = () => {
    const typed = link.trim();
    if (!typed) return;
    if (isInvite(typed)) {
      window.open(typed, '_blank');
      close();
      toast('Opened the invite in your browser');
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
              {failure !== null && <JoinError line={FAILED_LINES[failure] ?? FAILED_LINE} details={failure} />}
            </form>
          ),
          next: {
            label: invite ? 'Open in browser' : failure !== null ? 'Try again' : 'Join',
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
