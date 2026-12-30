import { countdown } from '@handline/app-core/shared';
// Connect a device: one link (the code is in it) on the address the daemon picks (Tailscale first), its QR and expiry. Once the device appears the sheet closes, says so and lights its row.
import qrcode from 'qrcode-generator';
import { Check, Copy, Download, Laptop, Link2, RotateCw, Share, Smartphone } from 'lucide-react';
import { useEffect, useMemo, useState } from 'react';
import { useMasterSignIn } from '#src/settings/data/signIn.ts';
import { useDevices } from '#src/settings/data/devices.ts';
import { DOWNLOAD } from '#src/connection/pairing.ts';
import { usePair, type Pairing } from '#src/settings/data/pair.ts';
import { PairSignIn, PairSignInFooter } from '#src/settings/PairSignIn.tsx';
import { Button } from '#src/ui/Button.tsx';
import { Segmented } from '#src/ui/Segmented.tsx';
import { useCopy } from '#src/ui/copy.ts';
import { usePeople } from '#src/settings/data/people.ts';
import { lightDevice } from '#src/settings/data/litDevice.ts';
import { Secret } from '#src/ui/Secret.tsx';
import { ModalFrame, openModal } from '#src/ui/modal.tsx';
import { toast } from '#src/ui/toast.tsx';
import { toastFailed } from '#src/ui/toastFailed.ts';
import { shell } from '#src/shell.ts';

/** The text as an SVG QR, drawn on white so a scanner reads it in the dark theme too. */
function Qr({ text }: { text: string }) {
  const svg = useMemo(() => {
    const q = qrcode(0, 'M');
    q.addData(text);
    q.make();
    return q.createSvgTag({ cellSize: 6, margin: 0, scalable: true });
  }, [text]);
  return (
    <div
      role="img"
      aria-label="Connect QR code"
      style={{ background: 'white' }}
      className="size-52 shrink-0 rounded-md p-2.5 [&>svg]:size-full"
      dangerouslySetInnerHTML={{ __html: svg }}
    />
  );
}

/** `expired`: the code and its link stay in place, dimmed, and the line under the link says so. */
function Invite({ invite, left, expired }: { invite: Pairing; left: number; expired: boolean }) {
  const dim = expired ? 'pointer-events-none opacity-30' : '';
  return (
    <div className="flex flex-wrap items-start gap-5">
      <div className={dim} inert={expired}>
        <Qr text={invite.link} />
      </div>
      <div className="flex min-w-56 flex-1 flex-col gap-2">
        <span className="text-xs text-muted">Link</span>
        {/* Hidden until its eye, a click copies it. */}
        <div className={dim} inert={expired}>
          <Secret value={invite.link} name="the link">
            <code className="line-clamp-3 text-xs [overflow-wrap:anywhere]">{invite.link}</code>
          </Secret>
        </div>
        {expired ? (
          <span role="status" className="text-xs font-medium text-warning-text">
            Link expired
          </span>
        ) : (
          <span className="text-xs text-muted">
            Valid for <b className="tabular-nums text-fg">{countdown(left)}</b>
          </span>
        )}
      </div>
    </div>
  );
}

/** The iPhone tab's two ways to hand the link over, as one joined pair; Share only where the shell has the macOS share menu. */
function LinkActions({ link }: { link: string | null }) {
  const { copied, copy } = useCopy();
  const share = shell()?.shareLink;
  const open = (button: HTMLElement) => {
    const { left, top } = button.getBoundingClientRect();
    if (link) void share?.(link, { x: left, y: top }).catch((e: unknown) => toastFailed('Did not share', e));
  };
  return (
    <span className="flex items-center">
      {share && (
        <Button icon={<Share />} className="rounded-r-none" disabled={!link} onClick={(e) => open(e.currentTarget)}>
          Share
        </Button>
      )}
      <Button
        icon={copied ? <Check /> : <Copy />}
        className={share ? '-ml-px rounded-l-none' : ''}
        disabled={!link}
        onClick={() => link && copy(link, 'Link')}
      >
        Copy link
      </Button>
    </span>
  );
}

/** What a device with no screen runs to sign in and ask for approval. */
const COMMAND = 'hl device app-account';

/** The three steps of adding one's own device; each step's own button sits under its text. */
function Steps({ email, signedOut }: { email: string | undefined; signedOut: boolean }) {
  const row = 'flex gap-3 border-b border-border py-2.5 text-sm last:border-b-0';
  return (
    <div className="flex flex-col">
      <div className={row}>
        <span className="w-3 text-muted tabular-nums">1</span>
        <div className="flex flex-col items-start gap-2">
          <span>Get Handline on it</span>
          <Button size="sm" variant="secondary" icon={<Download />} onClick={() => window.open(DOWNLOAD, '_blank', 'noopener')}>
            Download
          </Button>
        </div>
      </div>
      <div className={row}>
        <span className="w-3 text-muted tabular-nums">2</span>
        <div className="flex flex-col gap-1">
          {signedOut ? (
            <span>Open the join link there</span>
          ) : (
            <>
              <span>Sign in there</span>
              <span className="text-muted">{email ?? 'Same account as here'}</span>
            </>
          )}
        </div>
      </div>
      <div className={row}>
        <span className="w-3 text-muted tabular-nums">3</span>
        <span>Approve here or on iPhone</span>
      </div>
    </div>
  );
}

type Path = 'computer' | 'iphone';
const PATHS: readonly Path[] = ['iphone', 'computer'];

function Sheet({ close }: { close: () => void }) {
  const pair = usePair();
  const email = usePeople().mine?.account?.email;
  const devices = useDevices();
  const [known] = useState(() => new Set(devices.rows.filter((d) => !d.master).map((d) => d.id)));
  const [invite, setInvite] = useState<Pairing | null>(null);
  const [left, setLeft] = useState(0);
  const [path, setPath] = useState<Path>('iphone');

  // The time left is set with the invite, so a new code never renders a frame as expired.
  const make = () =>
    void pair.start().then(
      (p) => {
        setLeft(Math.max(0, p.expiresAt - Date.now()));
        setInvite(p);
      },
      () => undefined,
    );
  const signin = useMasterSignIn();
  // The sheet never opens on the sign-in: it is Use it anywhere, at the foot, while signed out.
  const [anywhere, setAnywhere] = useState(false);
  const signedOut = signin.state === 'out' || signin.state === 'waiting';
  const asking = anywhere && signedOut;
  useEffect(() => {
    make();
  }, []); // eslint-disable-line react-hooks/exhaustive-deps -- one code on opening
  useEffect(() => {
    if (signin.error) toast(signin.error, { tone: 'warning' });
  }, [signin.error]);

  useEffect(() => {
    if (!invite) return;
    const tick = () => setLeft(Math.max(0, invite.expiresAt - Date.now()));
    tick();
    const t = setInterval(tick, 500);
    return () => clearInterval(t);
  }, [invite]);

  const joined = devices.rows.find((d) => !d.master && !known.has(d.id));
  const joinedId = joined?.id;
  const joinedName = joined?.name;
  useEffect(() => {
    if (!joinedId) return;
    toast(`${joinedName} joined`);
    lightDevice(joinedId);
    close();
  }, [joinedId]); // eslint-disable-line react-hooks/exhaustive-deps -- once per device that joins

  const expired = invite !== null && left === 0;
  const failed = !invite && !!pair.error;
  const { copied, copy } = useCopy();
  const joinLink = invite && !pair.error && !expired ? invite.link : null;
  const footer = failed ? (
    <Button variant="primary" icon={<RotateCw />} onClick={make} busy={pair.pending}>
      New code
    </Button>
  ) : path === 'computer' ? (
    <>
      <Button variant="secondary" icon={<Copy />} onClick={() => copy(COMMAND, 'Command')}>
        Copy command
      </Button>
      <Button
        variant="primary"
        icon={copied ? <Check /> : <Link2 />}
        disabled={!joinLink}
        onClick={() => joinLink && copy(joinLink, 'Link')}
      >
        Copy join link
      </Button>
    </>
  ) : expired ? (
    <Button variant="primary" icon={<RotateCw />} onClick={make} busy={pair.pending}>
      New link
    </Button>
  ) : (
    <LinkActions link={joinLink} />
  );
  const iphone =
    invite && !pair.error ? (
      <Invite invite={invite} left={left} expired={expired} />
    ) : (
      <div className="flex min-h-10 items-center text-sm text-muted">{pair.error ? 'No code for the iPhone' : 'Making a code…'}</div>
    );
  const shown = (
    <div className="flex flex-col gap-4">
      <Segmented
        value={path}
        options={PATHS}
        // eslint-disable-next-line handline/copy -- the owner-approved words
        word={(p) => (p === 'computer' ? 'Computer' : 'iPhone')}
        icon={(p) => (p === 'computer' ? <Laptop size={14} /> : <Smartphone size={14} />)}
        onChange={setPath}
        label="Device"
      />
      <div className="min-h-52">{path === 'computer' ? <Steps email={email} signedOut={signedOut} /> : iphone}</div>
      {signedOut && (
        <div className="-mx-4 -mb-4 flex items-center gap-2 border-t border-border px-4 py-3 text-xs text-muted">
          {/* eslint-disable-next-line handline/copy -- the owner-approved words */}
          <span className="flex-1">Works while your iPhone is on the same network as this Mac.</span>
          <button type="button" onClick={() => setAnywhere(true)} className="text-fg underline">
            Use it anywhere
          </button>
        </div>
      )}
    </div>
  );
  return (
    <ModalFrame
      title="Connect a device"
      size="lg"
      onClose={close}
      footer={asking ? <PairSignInFooter skip={() => setAnywhere(false)} /> : footer}
    >
      {asking ? (
        <PairSignIn
          code={signin.code}
          url={signin.url}
          signIn={(p) => void signin.signIn(p)}
          waiting={signin.waiting}
          onCancel={() => void signin.cancel()}
        />
      ) : (
        shown
      )}
    </ModalFrame>
  );
}

export const openPairSheet = () => openModal<void>((close) => <Sheet close={() => close()} />);
