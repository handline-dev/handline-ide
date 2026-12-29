// Settings' Updates over the bridge: the installed app's channel, version and repository, picking a channel, and downloading in advance.
import type { Fail, InstalledApp } from '@handline/app-core/shared';
import { bad, fromWindow, type Reply, type Sender } from '#src/bridge.ts';
import { isChannel, type UpdateChannel } from '#src/update-channel.ts';

export interface UpdateChannelDeps {
  /** The channel updates come from; null for a build that reads none (a checkout). */
  get(): UpdateChannel | null;
  set(channel: UpdateChannel): void;
  /** Whether a found update is downloaded before Update is pressed. */
  ahead(): boolean;
  setAhead(on: boolean): void;
  /** Whether this Mac installs an update by itself while no window is open. */
  automatic(): boolean;
  setAutomatic(on: boolean): void;
  /** The running app's version; null for a checkout, whose version is Electron's. */
  version(): string | null;
  /** This Mac runs its master's version (pkg-follow.ts): its own channel is not picked. */
  following(): boolean;
  /** The address updates are read from now, on the channel in use; null for a build that reads none. */
  source(): string | null;
  /** The GitHub repository the app's releases are in (owner/name); null for a checkout. */
  repo: string | null;
}

/** Updates in Settings: the channel the app reads, picking another, updating automatically and downloading in advance. */
export class UpdateChannelCalls {
  private origin: string;
  private d: UpdateChannelDeps;
  constructor(origin: string, d: UpdateChannelDeps) {
    this.origin = origin;
    this.d = d;
  }
  get(e: Sender): ({ ok: true } & InstalledApp) | Fail<'bad_request'> {
    if (!fromWindow(e, this.origin)) return bad('not from the app window');
    const d = this.d;
    return {
      ok: true,
      channel: d.get(),
      version: d.version(),
      source: d.source(),
      ahead: d.ahead(),
      automatic: d.automatic(),
      following: d.following(),
      repo: d.repo,
    };
  }
  set(e: Sender, arg: unknown): Reply {
    if (!fromWindow(e, this.origin)) return bad('not from the app window');
    if (!isChannel(arg) || this.d.get() === null)
      return bad('setUpdateChannel takes stable, nightly or canary, on a build that reads updates');
    if (this.d.following()) return bad("This Mac runs the main computer's version, so the main computer picks the channel");
    this.d.set(arg);
    return { ok: true };
  }
  setAhead(e: Sender, arg: unknown): Reply {
    if (!fromWindow(e, this.origin)) return bad('not from the app window');
    if (typeof arg !== 'boolean' || this.d.get() === null)
      return bad('setDownloadAhead takes true or false, on a build that reads updates');
    this.d.setAhead(arg);
    return { ok: true };
  }
  /** This Mac's own, so it is taken while this Mac follows a master too. */
  setAutomatic(e: Sender, arg: unknown): Reply {
    if (!fromWindow(e, this.origin)) return bad('not from the app window');
    if (typeof arg !== 'boolean' || this.d.get() === null)
      return bad('setAutomaticUpdate takes true or false, on a build that reads updates');
    this.d.setAutomatic(arg);
    return { ok: true };
  }
}
