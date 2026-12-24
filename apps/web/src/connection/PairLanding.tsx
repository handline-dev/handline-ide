// The link's page: it tries the Handline app at once; if the window keeps its focus for a few seconds the app is probably not there, so
// the download comes first; pairing this browser is the last resort.
import { AppWindow, Download } from 'lucide-react';
import { useEffect, useState } from 'react';
import type { Invite } from '@handline/app-core/devices';
import { appLink, DOWNLOAD } from '#src/connection/pairing.ts';
import { Button } from '#src/ui/Button.tsx';
import { Spinner } from '#src/ui/Loading.tsx';

/** How long the page waits for the app to take the window's focus before it says the app did not open. */
const WAIT = 3000;

type Stage = 'opening' | 'missing' | 'opened';

export function PairLanding({ invite, onBrowser }: { invite: Invite; onBrowser: () => void }) {
  const [stage, setStage] = useState<Stage>('opening');
  const link = appLink(location.host, invite);
  const phone = /iPhone|iPad/.test(navigator.userAgent);
  useEffect(() => {
    const took = () => setStage('opened');
    const visibility = () => document.hidden && took();
    window.addEventListener('blur', took);
    document.addEventListener('visibilitychange', visibility);
    const timer = setTimeout(() => setStage((s) => (s === 'opening' ? 'missing' : s)), WAIT);
    location.href = link;
    return () => {
      window.removeEventListener('blur', took);
      document.removeEventListener('visibilitychange', visibility);
      clearTimeout(timer);
    };
  }, [link]);
  const open = (
    <Button
      variant={stage === 'missing' ? 'secondary' : 'primary'}
      icon={<AppWindow />}
      className="w-full"
      onClick={() => (location.href = link)}
    >
      Open Handline
    </Button>
  );
  return (
    <div className="grid min-h-screen place-items-center bg-surface px-4 text-sm text-fg">
      <div className="flex w-full max-w-xs flex-col items-center gap-3 rounded-2xl bg-bg p-6">
        <div className="grid size-11 place-items-center rounded-xl bg-accent text-lg font-bold text-accent-fg">H</div>
        <div className="flex flex-col items-center">
          <h1 className="text-lg font-semibold">Join a cluster</h1>
          <span className="text-xs text-muted">{location.host}</span>
        </div>
        {stage === 'opening' && (
          <>
            <span role="status" className="flex items-center gap-2 text-muted">
              <Spinner size={14} />
              Opening Handline
            </span>
            {open}
          </>
        )}
        {stage === 'missing' && (
          <>
            <a
              href={DOWNLOAD}
              target="_blank"
              rel="noreferrer"
              className="flex h-10 w-full items-center justify-center gap-2 rounded-md bg-accent px-4 text-base text-accent-fg hover:opacity-90"
            >
              <Download size={16} />
              {phone ? 'Download for iPhone' : 'Download for Mac'}
            </a>
            {open}
          </>
        )}
        {stage === 'opened' && (
          <>
            <span className="font-medium">Continue in Handline</span>
            <span className="text-xs text-muted">This tab can be closed</span>
          </>
        )}
        <span className="pt-4 text-xs text-muted">
          or{' '}
          <button type="button" className="underline hover:text-fg" onClick={onBrowser}>
            use this browser
          </button>
        </span>
      </div>
    </div>
  );
}
