// The sign-in step of Connect a device, Add person and Join: Continue with Google or GitHub opens the account server's page; while it waits,
// its code shows here to check against the page.
import { ExternalLink, X } from 'lucide-react';
import { Button } from '#src/ui/Button.tsx';
import { Spinner } from '#src/ui/Loading.tsx';

export function GoogleMark() {
  return (
    <svg viewBox="0 0 24 24" aria-hidden="true" fill="currentColor">
      <path d="M23.5 12.3c0-.8-.1-1.6-.2-2.3H12v4.5h6.5a5.6 5.6 0 0 1-2.4 3.6v3h3.9c2.2-2.1 3.5-5.1 3.5-8.8z" />
      <path d="M12 24c3.2 0 6-1.1 7.9-2.9l-3.9-3c-1 .7-2.4 1.1-4 1.1-3.1 0-5.7-2.1-6.6-4.9H1.4v3.1A12 12 0 0 0 12 24z" />
      <path d="M5.4 14.3a7.2 7.2 0 0 1 0-4.6V6.6h-4a12 12 0 0 0 0 10.8l4-3.1z" />
      <path d="M12 4.8c1.8 0 3.3.6 4.6 1.8l3.4-3.4A12 12 0 0 0 1.4 6.6l4 3.1C6.3 6.9 8.9 4.8 12 4.8z" />
    </svg>
  );
}

export function GitHubMark() {
  return (
    <svg viewBox="0 0 24 24" aria-hidden="true" fill="currentColor">
      <path d="M12 .3a12 12 0 0 0-3.8 23.4c.6.1.8-.3.8-.6v-2c-3.3.7-4-1.6-4-1.6-.6-1.4-1.4-1.8-1.4-1.8-1-.7.1-.7.1-.7 1.2.1 1.8 1.2 1.8 1.2 1 1.8 2.8 1.3 3.5 1 0-.8.4-1.3.7-1.6-2.7-.3-5.5-1.3-5.5-6 0-1.2.5-2.3 1.3-3.1-.2-.4-.6-1.6 0-3.2 0 0 1-.3 3.4 1.2a11.5 11.5 0 0 1 6 0c2.3-1.5 3.3-1.2 3.3-1.2.6 1.6.2 2.8 0 3.2.9.8 1.3 1.9 1.3 3.2 0 4.6-2.8 5.6-5.5 5.9.5.4.9 1.1.9 2.2v3.3c0 .3.1.7.8.6A12 12 0 0 0 12 .3" />
    </svg>
  );
}

export type Provider = 'google' | 'github';

/** Both buttons open the account server's page, where the person signs in with the provider they pressed; `waiting` is the one
 * pressed while the browser has not answered. */
export function SignInButtons({
  code,
  url,
  signIn,
  waiting = null,
  onCancel,
}: {
  code: string | null;
  url: string | null;
  signIn: (p: Provider) => void;
  waiting?: Provider | null;
  /** Ends the wait for the browser; the buttons come back. */
  onCancel?: () => void;
}) {
  const cancel = onCancel && (
    <Button size="sm" icon={<X />} onClick={onCancel}>
      Cancel
    </Button>
  );
  if (waiting && !code)
    return (
      <div className="flex items-center gap-2" role="status">
        <span className="mr-auto flex items-center gap-2 text-sm text-muted">
          <Spinner size={12} />
          Waiting for your browser
        </span>
        {cancel}
      </div>
    );
  if (code && url)
    return (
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
          {cancel}
        </span>
      </div>
    );
  return (
    <div className="flex flex-col gap-2">
      <Button
        size="lg"
        icon={<GoogleMark />}
        onClick={() => signIn('google')}
        busy={waiting === 'google'}
        disabled={!!waiting}
        className="justify-center"
      >
        Continue with Google
      </Button>
      <Button
        size="lg"
        icon={<GitHubMark />}
        onClick={() => signIn('github')}
        busy={waiting === 'github'}
        disabled={!!waiting}
        className="justify-center"
      >
        Continue with GitHub
      </Button>
    </div>
  );
}
