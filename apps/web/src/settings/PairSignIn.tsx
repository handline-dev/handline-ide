// Connect a device's first step while the master is not signed in: Continue with Google or GitHub lets a device on another network reach
// it; Same network only goes on to the link as it was.
import { Globe, Wifi } from 'lucide-react';
import { Button } from '#src/ui/Button.tsx';
import { SignInButtons, type Provider } from '#src/settings/SignInButtons.tsx';

export function PairSignIn({
  code,
  url,
  signIn,
  waiting,
}: {
  code: string | null;
  url: string | null;
  signIn: (p: Provider) => void;
  waiting: Provider | null;
}) {
  return (
    <div className="flex flex-col gap-3">
      <span className="flex items-center gap-2 text-sm font-medium">
        <Globe className="size-4" />
        Connect from anywhere
      </span>
      <SignInButtons code={code} url={url} signIn={signIn} waiting={waiting} />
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
