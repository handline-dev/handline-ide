// Connect a device's first step while the master is not signed in: Continue with Google or GitHub lets a device on another network reach
// it; Same network only goes on to the link as it was.
import { Wifi } from 'lucide-react';
import { Button } from '#src/ui/Button.tsx';
import { SignInButtons, type Provider } from '#src/settings/SignInButtons.tsx';

export function PairSignIn({
  code,
  url,
  signIn,
  waiting,
  onCancel,
}: {
  code: string | null;
  url: string | null;
  signIn: (p: Provider) => void;
  waiting: Provider | null;
  onCancel?: () => void;
}) {
  return (
    <div className="flex flex-col gap-3">
      <span className="text-sm text-muted">
        {'Sign in to reach this cluster from any network' /* copy-ok: the approved design's words */}
      </span>
      <SignInButtons code={code} url={url} signIn={signIn} waiting={waiting} onCancel={onCancel} />
    </div>
  );
}

export function PairSignInFooter({ skip }: { skip: () => void }) {
  return (
    <div className="flex w-full justify-end gap-2">
      <Button icon={<Wifi />} onClick={skip}>
        Same network only
      </Button>
    </div>
  );
}
