// The release updater once the window is up: the calls made before it start, and Settings' Updates.
import type { UpdateLooked } from '@handline/app-core/shared';
import { saveDownloadAhead } from '#src/app-life.ts';
import type { ChannelPick } from '#src/channel-pick.ts';
import type { AutoUpdate } from '#src/auto-update.ts';
import type { Settings, SettingsFile } from '#src/mode.ts';
import type { Follow } from '#src/pkg-follow.ts';
import { handleUpdateChannel, type lateRelease, startPkgUpdate } from '#src/pkg-update-app.ts';
import type { UpdateFlow } from '#src/update-flow.ts';

/** Starts the release updater and returns a person's look. */
export function startReleases(o: {
  origin: string;
  flow: UpdateFlow;
  idle: () => Promise<boolean>;
  channel: ChannelPick;
  follow: Pick<Follow, 'following' | 'press'>;
  release: ReturnType<typeof lateRelease>;
  settings: SettingsFile;
  current: Settings;
  auto: AutoUpdate;
}): () => Promise<UpdateLooked | null> {
  const ahead = { get: () => o.current.downloadAhead === true, set: saveDownloadAhead(o.settings, o.current) };
  const pkg = startPkgUpdate({ ...o, ahead: ahead.get });
  o.release.start(pkg);
  handleUpdateChannel({ origin: o.origin, pkg, channel: o.channel, ahead, auto: o.auto });
  return pkg.check;
}
