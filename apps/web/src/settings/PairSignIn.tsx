// Connect a device's first step while the master is not signed in: Sign in (Google or GitHub, on the account server's page) lets a device
// on another network reach it; Same network only goes on to the link as it was. While the page waits, its code shows here to check.
import { ExternalLink, Globe, Wifi } from 'lucide-react';
import { Button } from '#src/ui/Button.tsx';
import { Spinner } from '#src/ui/Loading.tsx';

export function PairSignIn({ code, url }: { code: string | null; url: string | null }) {
  return (
    <div className="flex min-h-40 flex-col gap-3">
      <span className="flex items-center gap-2 text-sm font-medium">
        <Globe className="size-4" />
        Connect from anywhere
      </span>
      {code && url ? (
        <div className="flex flex-col gap-2" role="status">
          <span className="text-xs text-muted">Code</span>
          <code className="text-lg tracking-widest tabular-nums">{code}</code>
          <span className="flex items-center gap-2 text-xs text-muted">
            <Spinner size={12} />
            Waiting for sign-in
            <a href={url} target="_blank" rel="noopener noreferrer" className="inline-flex items-center gap-1 text-accent">
              <ExternalLink className="size-3" />
              Open page
            </a>
          </span>
        </div>
      ) : (
        <span className="text-xs text-muted">Google or GitHub</span>
      )}
    </div>
  );
}

export function PairSignInFooter({ waiting, signIn, skip }: { waiting: boolean; signIn: () => void; skip: () => void }) {
  return (
    <div className="flex w-full justify-end gap-2">
      <Button icon={<Wifi />} onClick={skip}>
        Same network only
      </Button>
      <Button variant="primary" icon={<ExternalLink />} onClick={signIn} busy={waiting}>
        Sign in
      </Button>
    </div>
  );
}
