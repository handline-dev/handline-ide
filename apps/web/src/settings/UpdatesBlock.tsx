// The Updates block of Settings > General: the running version, the channel the installed app follows and where it reads it, and the update when one is ready.
import { UPDATE_CHANNELS, type ShellUpdate, type UpdateChannel as Channel } from '@handline/app-core/shared';
import { useRead } from '@handline/app-data';
import { RefreshCw } from 'lucide-react';
import { useEffect, useState } from 'react';
import { Block, Setting } from '#src/settings/Meter.tsx';
import { useUpdateAct } from '#src/sidebar/UpdateButton.tsx';
import { shell } from '#src/shell.ts';
import { Button } from '#src/ui/Button.tsx';
import { Segmented } from '#src/ui/Segmented.tsx';
import { Toggle } from '#src/ui/Toggle.tsx';

const WORD: Record<Channel, string> = { stable: 'Stable', nightly: 'Nightly', canary: 'Canary' };

type Installed = { channel: Channel | null; version: string | null; source: string | null; ahead: boolean; following: boolean };

/** A GitHub release address as its repository and tag; any other address without its scheme. */
function shortSource(url: string): string {
  const m = /github\.com\/(?<repo>[^/]+\/[^/]+)\/releases\/download\/(?<tag>[^/?#]+)/.exec(url)?.groups;
  return m ? `${m.repo} · ${m.tag}` : url.replace(/^https?:\/\//, '');
}

/** The installed app's version (null for a checkout), channel and update address; null in a browser. */
function useInstalled(): [Installed | null, (c: Channel) => void, (on: boolean) => void] {
  const [now, setNow] = useState<Installed | null>(null);
  const [read, setRead] = useState(0);
  useEffect(() => {
    let live = true;
    void shell()
      ?.updateChannel?.()
      .then(
        (r) =>
          live &&
          r.ok &&
          setNow({ channel: r.channel, version: r.version, source: r.source, ahead: r.ahead, following: r.following === true }),
      );
    return () => {
      live = false;
    };
  }, [read]);
  const pick = (c: Channel) => {
    setNow((n) => n && { ...n, channel: c });
    void shell()
      ?.setUpdateChannel?.(c)
      .finally(() => setRead((k) => k + 1));
  };
  const setAhead = (on: boolean) => {
    setNow((n) => n && { ...n, ahead: on });
    void shell()
      ?.setDownloadAhead?.(on)
      .finally(() => setRead((k) => k + 1));
  };
  return [now, pick, setAhead];
}

/** A release that still has to be downloaded; a build made under a running app has no version and is ready as it is. */
const offered = (u: ShellUpdate | null) => !!u?.version && !u.downloaded;

function line(u: ShellUpdate | null): string {
  if (u?.phase === 'ready' || u?.phase === 'later') return offered(u) ? 'An update is available.' : 'An update is ready.';
  if (u?.phase === 'preparing') return u.step || 'Preparing an update…';
  if (u?.phase === 'failed') return u.fix ? u.reason : `The update did not finish. ${u.reason}`;
  return 'Handline is up to date.';
}

export function UpdatesBlock() {
  const [app, pick, setAhead] = useInstalled();
  const daemon = useRead('daemon.status', {}).data?.version;
  const [u, setU] = useState<ShellUpdate | null>(null);
  useEffect(() => shell()?.onUpdate?.(setU), []);
  const update = useUpdateAct();
  const version = app?.version ?? daemon;
  if (!version) return null;
  const following = app?.following === true; // the master's channel is the cluster's
  const channel = following ? null : (app?.channel ?? null);
  const ready = u?.phase === 'ready' || u?.phase === 'later';
  const failed = u?.phase === 'failed';
  const restartLabel = offered(u) ? 'Update' : 'Restart to update';
  const actLabel = ready ? restartLabel : u?.fix === 'move' ? 'Move' : 'Try again';
  return (
    <Block title="Updates">
      <Setting
        title={`Handline ${version}${channel ? ` · ${WORD[channel]}` : ''}`}
        note={app?.source ? shortSource(app.source) : undefined}
      >
        {null}
      </Setting>
      {(channel || following) && (
        <>
          {channel && (
            <Setting title="Channel" note="Stable moves when it is promoted by hand, Nightly once a day, Canary every 30 minutes.">
              <Segmented label="Update channel" value={channel} options={UPDATE_CHANNELS} word={(c) => WORD[c]} onChange={pick} />
            </Setting>
          )}
          {channel && (
            <Setting title="Download updates in advance">
              <Toggle label="Download updates in advance" on={app?.ahead === true} onChange={setAhead} />
            </Setting>
          )}
          <Setting title={line(u)}>
            {(ready || failed) && (
              <Button
                variant="primary"
                icon={<RefreshCw />}
                busy={update.busy !== null && update.busy !== 'details'}
                onClick={() => update.act(ready ? 'restart' : 'retry')}
              >
                {actLabel}
              </Button>
            )}
            {failed && !u?.fix && (
              <Button busy={update.busy === 'details'} onClick={() => update.act('details')}>
                Details
              </Button>
            )}
          </Setting>
        </>
      )}
    </Block>
  );
}
