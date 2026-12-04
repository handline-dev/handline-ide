import { countdown } from '#src/format/time.ts';
// Connect a device: the address the device reaches this Mac by, then its link (the code is in it), QR and expiry. A Wi-Fi link gets no
// QR: only another Mac's app, which pins the certificate, can open it. Once the device appears the sheet closes, says so and lights its row.
import qrcode from 'qrcode-generator';
import { Check, Globe, Laptop, RotateCw, Smartphone } from 'lucide-react';
import { HoverCard } from '#src/ui/HoverCard.tsx';
import { useEffect, useMemo, useState } from 'react';
import { useDevices } from '#src/settings/data/devices.ts';
import { usePair, type Pairing } from '#src/settings/data/pair.ts';
import { Button } from '#src/ui/Button.tsx';
import { ChoiceList } from '#src/ui/ChoiceList.tsx';
import { useRead } from '@handline/app-data';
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
      aria-label="Pairing QR code"
      style={{ background: 'white' }}
      className="size-40 shrink-0 rounded-md p-2.5 [&>svg]:size-full"
      dangerouslySetInnerHTML={{ __html: svg }}
    />
  );
}

/** The Tailscale choice while this Mac has no Tailscale address: shown faded, a click opens how to set it up. */
const TAILSCALE = 'Tailscale';

/** The addresses a device can be paired on, Tailscale's first: every one listed, as device.pair opens the door of the one it names, or
 *  only those listening while network_addresses fixes which are served. */
function useHosts() {
  const read = useRead('connection.addresses', {}).data;
  const all = (read?.addresses ?? []).filter((a) => !read?.network_addresses || a.listening);
  // Its MagicDNS name when it has one (the link another device opens by name), else its IP.
  const ts = all.find((a) => a.kind === 'tailscale_name') ?? all.find((a) => a.kind === 'tailscale');
  const rest = all.filter((a) => a.kind !== 'tailscale' && a.kind !== 'tailscale_name');
  const listed = ts ? [ts, ...rest] : rest;
  // The network port each is on (en0, utun3), for whoever needs to tell them apart.
  const ports = new Map(listed.map((a) => [a.host, a.interface]));
  const local = new Set(listed.filter((a) => a.kind === 'lan' || a.kind === 'mdns').map((a) => a.host));
  return { ts: ts?.host, hosts: listed.map((a) => a.host), ports, local };
}

/** How to set up Tailscale, in a popup: the dimmed Tailscale row opens it while this Mac has none. */
const openTailscaleGuide = () =>
  void openModal<void>((close) => (
    <ModalFrame title="Set up Tailscale" onClose={() => close()} footer={<Button onClick={() => close()}>Close</Button>}>
      <ol className="list-decimal pl-5 text-sm">
        <li>
          Install{' '}
          <a href="https://tailscale.com/download" target="_blank" rel="noreferrer" className="text-accent hover:underline">
            Tailscale
          </a>{' '}
          on this Mac and on the device, and sign in to the same account on both.
        </li>
        <li>Open Connect a device again: its Tailscale address is then a choice.</li>
      </ol>
    </ModalFrame>
  ));

/** Step one: the address the device connects to, each by its IP; Tailscale's carries a badge. Without Tailscale its row is dimmed
 *  and opens how to set it up. */
function Hosts({ value, onPick }: { value: string; onPick: (host: string) => void }) {
  const { ts, hosts, ports, local } = useHosts();
  const options = ts ? hosts : [...hosts, TAILSCALE];
  return (
    <div className="flex min-h-40 flex-col gap-3">
      <ChoiceList
        label="Address"
        value={value}
        rows={options.map((h) => ({
          value: h,
          label: h === TAILSCALE ? '–' : h,
          badges: [ports.get(h), h === ts || h === TAILSCALE ? 'tailscale' : ''].filter((b): b is string => !!b),
          aside: h === TAILSCALE ? 'not set up' : <Clients local={local.has(h)} />,
          dim: h === TAILSCALE,
        }))}
        onPick={(h) => (h === TAILSCALE ? openTailscaleGuide() : onPick(h))}
      />
    </div>
  );
}

/** Who can connect on an address: on a local one only another Mac's app, which pins Handline's own certificate. */
const CLIENTS = [
  { icon: Globe, name: 'Web', off: "A browser trusts only a real certificate; this address has Handline's own" },
  { icon: Laptop, name: 'Mac app', off: '' },
  { icon: Smartphone, name: 'Phone app', off: 'The phone app does not pin a certificate yet' },
] as const;

function Clients({ local }: { local: boolean }) {
  return (
    <span className="flex items-center gap-1.5">
      {CLIENTS.map(({ icon: Icon, name, off }) => {
        const no = local && !!off;
        return (
          <HoverCard
            key={name}
            side="top"
            trigger={
              <span aria-label={`${name}: ${no ? 'no' : 'yes'}`} className={`relative ${no ? 'text-muted' : 'text-fg'}`}>
                <Icon size={14} />
                {/* Off is struck through, not only greyed. */}
                {no && <span className="absolute top-1/2 left-0 h-px w-full -rotate-45 bg-current" aria-hidden />}
              </span>
            }
          >
            <p className="max-w-64 text-xs">{no ? `${name}: ${off}` : `${name} can connect`}</p>
          </HoverCard>
        );
      })}
    </span>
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

function Sheet({ close }: { close: () => void }) {
  const pair = usePair();
  const devices = useDevices();
  const [known] = useState(() => new Set(devices.rows.filter((d) => !d.master).map((d) => d.id)));
  const [invite, setInvite] = useState<Pairing | null>(null);
  const [left, setLeft] = useState(0);

  // The time left is set with the invite, so a new code never renders a frame as expired.
  const make = (host?: string) =>
    void pair.start(host).then(
      (p) => {
        setLeft(Math.max(0, p.expiresAt - Date.now()));
        setInvite(p);
      },
      () => undefined,
    );
  // Step one lists the addresses; picking one makes the code for its door.
  const [host, setHost] = useState('');
  const [step, setStep] = useState<'address' | 'code'>('address');
  const pick = (h: string) => {
    setHost(h);
    setStep('code');
    make(h);
  };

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
  const backToAddress = () => {
    setStep('address');
    setInvite(null);
  };
  const footer = (
    <div className="flex w-full justify-end gap-2">
      {step === 'code' && <Button onClick={backToAddress}>Back</Button>}
      {step === 'address' ? (
        <Button onClick={close}>Cancel</Button>
      ) : invite || !pair.error ? (
        <Button {...(expired ? { variant: 'secondary' as const } : { variant: 'primary' as const, icon: <Check /> })} onClick={close}>
          Done
        </Button>
      ) : (
        <Button variant="primary" icon={<RotateCw />} onClick={() => make(host)} disabled={pair.pending}>
          New code
        </Button>
      )}
    </div>
  );
  const shown =
    step === 'address' ? (
      <Hosts value={host} onPick={pick} />
    ) : invite && !pair.error ? (
      <div className="flex flex-col gap-3">
        <span className="text-xs text-muted">{host}</span>
        <Invite invite={invite} left={left} renew={expired && !pair.pending ? () => make(host) : null} />
      </div>
    ) : (
      <div className="flex min-h-40 flex-col justify-center gap-2 text-sm">
        {pair.error ? (
          <p className="text-danger" role="alert">
            {pair.error}
          </p>
        ) : (
          <p className="text-muted">Making a code…</p>
        )}
      </div>
    );
  return (
    <ModalFrame title="Connect a device" size="lg" onClose={close} footer={footer}>
      {shown}
    </ModalFrame>
  );
}

export const openPairSheet = () => openModal<void>((close) => <Sheet close={() => close()} />);
