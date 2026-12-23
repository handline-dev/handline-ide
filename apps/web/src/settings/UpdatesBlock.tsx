// The Updates block of Settings > General: the running version, the channel the installed app follows and where it reads it, and the update when one is ready.
import {
  type InstalledApp,
  releasesPage,
  UPDATE_CHANNELS,
  type ShellUpdate,
  type UpdateChannel as Channel,
} from '@handline/app-core/shared';
import { useRead } from '@handline/app-data';
import { Download, RefreshCw } from 'lucide-react';
import { Block, Setting } from '#src/settings/Meter.tsx';
import { useUpdateAct } from '#src/sidebar/UpdateButton.tsx';
import { shell } from '#src/shell.ts';
import { installed, useShellInstalled, useShellUpdateValue } from '#src/shell-values.ts';
import { useClusterUpdate } from '#src/settings/data/clusterUpdate.ts';
import { useUpdateOffer } from '#src/settings/useUpdateOffer.ts';
import { wholeLabel } from '#src/sidebar/UpdateSteps.tsx';
import { Button } from '#src/ui/Button.tsx';
import { Spinner } from '#src/ui/Loading.tsx';
import { OutLink } from '#src/ui/OutLink.tsx';
import { Segmented } from '#src/ui/Segmented.tsx';
import { Toggle } from '#src/ui/Toggle.tsx';
import { choicesOf, useSettingItem } from '#src/settings/data/settingItem.ts';

const WORD: Record<Channel, string> = { stable: 'Stable', nightly: 'Nightly', canary: 'Canary' };

/** A GitHub release address as its repository and tag; any other address without its scheme. */
function shortSource(url: string): string {
  const m = /github\.com\/(?<repo>[^/]+\/[^/]+)\/releases\/download\/(?<tag>[^/?#]+)/.exec(url)?.groups;
  return m ? `${m.repo} · ${m.tag}` : url.replace(/^https?:\/\//, '');
}

/** The installed app's version (null for a checkout), channel and update address; null in a browser. */
function useInstalled(): [InstalledApp | null, (c: Channel) => void, (on: boolean) => void] {
  const now = useShellInstalled() ?? null;
  const pick = (c: Channel) => {
    installed.guess(now && { ...now, channel: c });
    void shell()?.setUpdateChannel?.(c).finally(installed.again);
  };
  const setAhead = (on: boolean) => {
    installed.guess(now && { ...now, ahead: on });
    void shell()?.setDownloadAhead?.(on).finally(installed.again);
  };
  return [now, pick, setAhead];
}

/** A release that still has to be downloaded; a build made under a running app has no version and is ready as it is. */
const offered = (u: ShellUpdate | null) => !!u?.version && !u.downloaded;

function line(u: ShellUpdate | null): string {
  if (u?.phase === 'ready' || u?.phase === 'later') return offered(u) ? 'Update available' : 'Update ready';
  if (u?.phase === 'preparing') return u.step || 'Preparing an update…';
  if (u?.phase === 'failed') return u.fix ? u.reason : `Update did not finish: ${u.reason}`;
  return 'Up to date';
}

export function UpdatesBlock() {
  const [app, pick, setAhead] = useInstalled();
  const { item: channelSetting } = useSettingItem('update_channel', { device: '' });
  const channels = channelSetting ? (choicesOf(channelSetting) as Channel[]) : UPDATE_CHANNELS;
  const daemon = useRead('daemon.status', {}).data?.version;
  const u = useShellUpdateValue();
  const { act, busy } = useUpdateAct();
  const step = useClusterUpdate();
  const offer = useUpdateOffer(step);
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
        {app?.repo ? <OutLink href={releasesPage(app.repo, channel)}>Release notes</OutLink> : null}
      </Setting>
      {(channel || following) && (
        <>
          {channel && (
            <Setting title="Channel" note="Nightly: daily · Canary: every 30 min">
              <Segmented
                label={channelSetting?.label ?? ''}
                value={channel}
                options={channels}
                word={(c) => WORD[c] ?? c}
                onChange={pick}
              />
            </Setting>
          )}
          {channel && (
            <Setting title="Download updates in advance">
              <Toggle label="Download updates in advance" on={app?.ahead === true} onChange={setAhead} />
            </Setting>
          )}
          <Setting title={!ready && !failed && step ? 'Updating…' : !ready && !failed && offer ? offer.text : line(u)}>
            {(ready || failed) && (
              <Button
                variant="primary"
                icon={<RefreshCw />}
                busy={busy !== null && busy !== 'details'}
                onClick={() => act(ready ? 'restart' : 'retry')}
              >
                {actLabel}
              </Button>
            )}
            {!ready && !failed && (offer || step) && (
              <Button
                variant="primary"
                icon={step ? <Spinner /> : <Download />}
                busy={!!step}
                progress={step?.fraction}
                onClick={offer?.press}
              >
                {step ? (
                  <span className="tabular-nums">
                    {step.total > 1 ? `Updating ${step.done}/${step.total}` : wholeLabel(step, step.fraction)}
                  </span>
                ) : (
                  offer?.label
                )}
              </Button>
            )}
            {failed && !u?.fix && (
              <Button busy={busy === 'details'} onClick={() => act('details')}>
                Details
              </Button>
            )}
          </Setting>
        </>
      )}
    </Block>
  );
}
