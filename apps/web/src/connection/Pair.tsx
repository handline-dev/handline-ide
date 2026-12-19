// Pairing this browser: the code from `hl device pair`, or a link from Settings › Devices › Connect a device (`#pair=<code>`), whose page
// first offers the Handline app, which opens the same link as handline://, or this browser, which pairs by itself.
import { useKept } from '@handline/app-react';
import { type Invite, invite as inviteOf } from '@handline/app-core/devices';
import type { KV } from '@handline/app-core/shared';
import { webSocketTransport } from '@handline/client';
import { useEffect, useState, type SubmitEvent } from 'react';
import { appLink, deviceName, pairWith } from '#src/connection/pairing.ts';
import { Button } from '#src/ui/Button.tsx';
import { toastFailed } from '#src/ui/toastFailed.ts';
import { ChoiceCards } from '#src/ui/ChoiceCards.tsx';
import { AppWindow, Globe, Link } from 'lucide-react';

export function Pair({
  url,
  storage,
  lost,
  onPaired,
}: {
  url: string;
  storage: KV | null;
  lost: boolean;
  onPaired: (token: string) => void;
}) {
  const [invite] = useState(() => inviteOf(location.hash));
  useEffect(() => {
    if (invite) history.replaceState(history.state, '', location.pathname + location.search); // the code is not left in the address bar
  }, [invite]);
  const [here, setHere] = useState(false);
  if (invite && !here) return <Landing invite={invite} onBrowser={() => setHere(true)} />;
  return <PairForm url={url} storage={storage} lost={lost} onPaired={onPaired} invite={invite?.code ?? null} />;
}

/** The link's page: open it in the Handline app, or use it in this browser. */
function Landing({ invite, onBrowser }: { invite: Invite; onBrowser: () => void }) {
  return (
    <div className="mx-auto mt-32 flex max-w-md flex-col gap-4 px-4 text-sm text-fg">
      <h1 className="text-lg font-semibold">Open this link in</h1>
      <ChoiceCards
        label="Open this link in"
        onPick={(v) => (v === 'app' ? (location.href = appLink(location.host, invite)) : onBrowser())}
        cards={[
          { value: 'app', icon: AppWindow, label: 'The Handline app' },
          { value: 'browser', icon: Globe, label: 'This browser' },
        ]}
      />
    </div>
  );
}

function PairForm({
  url,
  storage,
  lost,
  onPaired,
  invite,
}: {
  url: string;
  storage: KV | null;
  lost: boolean;
  onPaired: (token: string) => void;
  invite: string | null;
}) {
  const [text, setText] = useKept('pair:code', invite ?? '');
  const [busy, setBusy] = useState(!!invite);
  const pair = (code: string) =>
    pairWith({ url, pasted: code, store: storage, open: webSocketTransport, name: deviceName() }).then(onPaired, (e: unknown) => {
      toastFailed('Not connected', e instanceof Error ? e.message : String(e));
      setBusy(false);
    });
  const submit = (code: string) => {
    setBusy(true);
    void pair(code);
  };
  useEffect(() => {
    if (invite) void pair(invite);
  }, []); // eslint-disable-line react-hooks/exhaustive-deps -- once, for the link the page opened with

  const submitCode = (e: SubmitEvent<HTMLFormElement>) => {
    e.preventDefault();
    if (text.trim() && !busy) submit(text);
  };
  return (
    <form className="mx-auto mt-32 flex max-w-sm flex-col gap-3 px-4 text-sm text-fg" onSubmit={submitCode}>
      <h1 className="text-lg font-semibold">Connect this browser</h1>
      {lost && <p className="text-muted">No longer connected</p>}
      <p className="text-muted">
        In a terminal run <code>hl device pair</code> and paste the code or link {/* copy-ok: the command's own name */}
      </p>
      <input
        autoFocus
        value={text}
        onChange={(e) => setText(e.target.value)}
        placeholder="Code"
        aria-label="Code"
        className="h-8 rounded-md border border-border bg-bg px-2 outline-none placeholder:text-muted focus:border-accent"
      />
      <Button type="submit" variant="primary" icon={<Link />} disabled={busy || !text.trim()}>
        {busy ? 'Connecting…' : 'Connect'}
      </Button>
    </form>
  );
}
