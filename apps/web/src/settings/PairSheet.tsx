import { countdown } from '@handline/app-core/shared';
// Connect a device: one link (the code is in it) on the address the daemon picks (Tailscale first), its QR and expiry. A Wi-Fi link gets
// no QR: only another Mac's app, which pins the certificate, can open it. Once the device appears the sheet closes, says so and lights its row.
import qrcode from 'qrcode-generator';
import { Check, Copy, RotateCw } from 'lucide-react';
import { useEffect, useMemo, useState } from 'react';
import { useMasterSignIn } from '#src/settings/data/signIn.ts';
import { useDevices } from '#src/settings/data/devices.ts';
import { usePair, type Pairing } from '#src/settings/data/pair.ts';
import { PairSignIn, PairSignInFooter } from '#src/settings/PairSignIn.tsx';
import { Button } from '#src/ui/Button.tsx';
import { Spinner } from '#src/ui/Loading.tsx';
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
          <span className={`text-xs text-muted ${renew ? 'invisible' : ''}`}>
            Valid for <b className="tabular-nums text-fg">{countdown(left)}</b>
          </span>
        </div>
      </div>
      {renew && (
        <div className="absolute inset-0 grid place-items-center">
          <div role="status" className="flex flex-col items-center gap-2 rounded-lg border border-border bg-bg px-5 py-3">
            <span className="text-sm font-medium">Expired</span>
            <Button variant="primary" icon={<RotateCw />} onClick={renew}>
              New code
            </Button>
          </div>
        </div>
      )}
    </div>
  );
}

const DOWNLOAD = 'https://handline.dev/download';
/** What a device with no screen runs to sign in and ask for approval. */
const COMMAND = 'hl device app-account';

/** The three steps of adding one's own device, and that the sheet waits for it. */
function Steps({ email }: { email: string | undefined }) {
  const { copied, copy } = useCopy();
  const row = 'flex items-center gap-3 border-b border-border py-2.5 text-sm';
  return (
    <div className="flex flex-col">
      <div className={row}>
        <span className="text-muted tabular-nums">1</span>
        <span className="flex-1">Get Handline on it</span>
        <a className="text-accent hover:underline" href={DOWNLOAD} target="_blank" rel="noreferrer">
          {'handline.dev/download' /* local-ref-ok: the product's own address */}
        </a>
      </div>
      <div className={row}>
        <span className="text-muted tabular-nums">2</span>
        <span className="flex-1">Sign in there</span>
        {email && <span className="text-muted">{email}</span>}
      </div>
      <div className={row}>
        <span className="text-muted tabular-nums">3</span>
        <span className="flex-1">Approve here or on iPhone</span>
      </div>
      <div className="flex items-center gap-2 pt-3 text-sm text-muted" role="status">
        <Spinner size={14} />
        Waiting for the device
      </div>
      <div className="flex items-center gap-2 pt-1 text-xs text-muted">
        No screen on it?
        <Button size="sm" variant="ghost" icon={copied ? <Check /> : <Copy />} onClick={() => copy(COMMAND, 'Command')}>
          Copy a command
        </Button>
      </div>
    </div>
  );
}

function Sheet({ close }: { close: () => void }) {
  const pair = usePair();
  const email = usePeople().mine?.account?.email;
  const devices = useDevices();
  const [known] = useState(() => new Set(devices.rows.filter((d) => !d.master).map((d) => d.id)));
  const [invite, setInvite] = useState<Pairing | null>(null);
  const [left, setLeft] = useState(0);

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
  const [local, setLocal] = useState(false);
  const asking = !local && (signin.state === 'out' || signin.state === 'waiting');
  const ready = signin.state === 'in' || local;
  useEffect(() => {
    if (ready) make();
  }, [ready]); // eslint-disable-line react-hooks/exhaustive-deps -- one code once the sign-in is settled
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
  const footer = (
    <div className="flex w-full justify-end gap-2">
      {invite || !pair.error ? (
        <Button {...(expired ? { variant: 'secondary' as const } : { variant: 'primary' as const, icon: <Check /> })} onClick={close}>
          Done
        </Button>
      ) : (
        <Button variant="primary" icon={<RotateCw />} onClick={make} busy={pair.pending}>
          New code
        </Button>
      )}
    </div>
  );
  const shown =
    invite && !pair.error ? (
      <div className="flex flex-col gap-4">
        <Steps email={email} />
        <div className="flex flex-col gap-2 border-t border-border pt-3">
          <span className="text-xs font-medium text-muted">iPhone</span>
          <Invite invite={invite} left={left} renew={expired && !pair.pending ? make : null} />
        </div>
      </div>
    ) : (
      <div className="flex flex-col gap-4">
        <Steps email={email} />
        <div className="flex min-h-10 items-center text-sm text-muted">{pair.error ? 'No code for the iPhone' : 'Making a code…'}</div>
      </div>
    );
  return (
    <ModalFrame title="Add my device" size="lg" footer={asking ? <PairSignInFooter skip={() => setLocal(true)} /> : footer}>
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
