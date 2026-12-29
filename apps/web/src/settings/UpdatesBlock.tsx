// The Updates block of Settings > General: the running version, the channel the installed app follows and where it reads it, and the update when one is ready.
import {
  type InstalledApp,
  releasesPage,
  UPDATE_CHANNELS,
  type ShellUpdate,
  type UpdateChannel as Channel,
} from '@handline/app-core/shared';
import { useRead, useWrite } from '@handline/app-data';
import { ArrowUpRight, Download, RefreshCw } from 'lucide-react';
import { useState } from 'react';
import { toast } from '#src/ui/toast.tsx';
import { Block, Setting } from '#src/settings/Meter.tsx';
import { useUpdateAct } from '#src/sidebar/UpdateButton.tsx';
import { shell } from '#src/shell.ts';
import { installed, useShellInstalled, useShellUpdateValue } from '#src/shell-values.ts';
import { useClusterUpdate } from '#src/settings/data/clusterUpdate.ts';
import { useUpdateOffer } from '#src/settings/useUpdateOffer.ts';
import { wholeLabel } from '#src/sidebar/UpdateSteps.tsx';
import { Button } from '#src/ui/Button.tsx';
import { Spinner } from '#src/ui/Loading.tsx';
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
  const team = useWrite('setting.set');
  const pick = (c: Channel) => {
    installed.guess(now && { ...now, channel: c });
    // This app first, then the team's: the daemon keeps the team's and has the main computer's app read it.
    void shell()
      ?.setUpdateChannel?.(c)
      .then(() => team.mutate({ key: 'update_channel', value: c }))
      .finally(installed.again);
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
  const { item: channelSetting } = useSettingItem('update_channel');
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
  const notes = app?.repo ? releasesPage(app.repo, channel) : null;
  const status = !ready && !failed && step ? 'Updating…' : !ready && !failed && offer ? offer.text : line(u);
  const actions = (
    <>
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
        <Button variant="primary" icon={step ? <Spinner /> : <Download />} busy={!!step} progress={step?.fraction} onClick={offer?.press}>
          {step ? (
            <span className="tabular-nums">{step.total > 1 ? `Updating ${step.done}/${step.total}` : wholeLabel(step, step.fraction)}</span>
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
    </>
  );
  return (
    <Block title="Updates" icon={<RefreshCw size={16} />}>
      <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-3 px-4 py-4">
        <div className="flex min-w-0 flex-col gap-0.5">
          <span className="text-lg font-semibold text-fg">
            Handline {version}
            {channel ? ` · ${WORD[channel]}` : ''}
          </span>
          <span className="text-sm text-muted">{status}</span>
          {app?.source && <span className="truncate text-xs text-muted">{shortSource(app.source)}</span>}
        </div>
        <div className="flex items-center gap-2">
          {actions}
          <CheckNow />
          {notes && (
            <Button icon={<ArrowUpRight />} onClick={() => window.open(notes, '_blank', 'noreferrer')}>
              Release notes
            </Button>
          )}
        </div>
      </div>
      {channel && (
        <Setting title="Channel" note="Nightly: daily · Canary: every 30 min">
          <Segmented label={channelSetting?.label ?? ''} value={channel} options={channels} word={(c) => WORD[c] ?? c} onChange={pick} />
        </Setting>
      )}
      {channel && (
        <Setting title="Download updates in advance">
          <Toggle label="Download updates in advance" on={app?.ahead === true} onChange={setAhead} />
        </Setting>
      )}
    </Block>
  );
}

const LOOKED = { none: 'No newer version', failed: "Couldn't check for updates" };

/** Looks for a newer version now; one that is found shows in the row above, one not found or a failed look is a toast. */
function CheckNow() {
  const [looking, setLooking] = useState(false);
  if (!shell()?.checkUpdate) return null;
  const look = () => {
    setLooking(true);
    void shell()
      ?.checkUpdate?.()
      .then((r) => {
        const found = r?.ok ? r.found : 'failed';
        if (found === 'none' || found === 'failed') toast(LOOKED[found]);
      })
      .catch(() => toast(LOOKED.failed))
      .finally(() => setLooking(false));
  };
  return (
    <Button icon={<RefreshCw />} busy={looking} onClick={look}>
      Check for updates
    </Button>
  );
}
