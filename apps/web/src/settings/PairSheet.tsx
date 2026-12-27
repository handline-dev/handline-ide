import { countdown } from '@handline/app-core/shared';
// Connect a device: one link (the code is in it) on the address the daemon picks (Tailscale first), its QR and expiry. A Wi-Fi link gets
// no QR: only another Mac's app, which pins the certificate, can open it. Once the device appears the sheet closes, says so and lights its row.
import qrcode from 'qrcode-generator';
import { Check, Copy, Download, Laptop, Link2, RotateCw, Smartphone } from 'lucide-react';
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
      className="size-40 shrink-0 rounded-md p-2.5 [&>svg]:size-full"
      dangerouslySetInnerHTML={{ __html: svg }}
    />
  );
}

/** `renew`: once the code has expired, it stays in place dimmed under Expired and this button makes a new one. */
function Invite({ invite, left, renew }: { invite: Pairing; left: number; renew: (() => void) | null }) {
  // A self-made certificate's fingerprint marks a Wi-Fi link: a Mac app pins it, a browser could not tell it from a fake.
  const wifi = invite.fingerprint !== '';
  const { copied, copy } = useCopy();
  return (
    <div className="relative">
      <div className={`flex flex-wrap items-start gap-5 ${renew ? 'pointer-events-none opacity-30' : ''}`} aria-hidden={!!renew}>
        {!wifi && <Qr text={invite.link} />}
        <div className="flex min-w-56 flex-1 flex-col gap-2">
          {/* Hidden until its eye, a click copies it. */}
          <span className="text-xs text-muted">Link</span>
          <Secret value={invite.link} name="the link">
            <code className="text-xs [overflow-wrap:anywhere]">{invite.link}</code>
          </Secret>
          <Button
            size="sm"
            variant="secondary"
            icon={copied ? <Check /> : <Copy />}
            onClick={() => copy(invite.link, 'Link')}
            className="self-start"
          >
            Copy link
          </Button>
          <span className={`text-xs text-muted ${renew ? 'invisible' : ''}`}>
            Valid for <b className="tabular-nums text-fg">{countdown(left)}</b>
          </span>
        </div>
      </div>
      {renew && (
        <div className="absolute inset-0 grid place-items-center">
          <div role="status" className="flex flex-col items-center gap-2 rounded-lg border border-border bg-bg px-5 py-3">
            <span className="text-sm font-medium">Link expired</span>
            <Button variant="primary" icon={<RotateCw />} onClick={renew}>
              New link
            </Button>
          </div>
        </div>
      )}
    </div>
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
  ) : null;
  const iphone =
    invite && !pair.error ? (
      <Invite invite={invite} left={left} renew={expired && !pair.pending ? make : null} />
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
