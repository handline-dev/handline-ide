// The update channel this app reads: the one picked (in Settings, or through its daemon's setting.set), else its build's own. The
// settings file keeps the pick; the app reports the channel (app.state, app.json), so the daemon keeps no copy.
import type { Settings, SettingsFile } from '#src/mode.ts';
import { isChannel, type UpdateChannel } from '#src/update-channel.ts';

export class ChannelPick {
  /** The build's own channel; null for a build that reads no updates (a checkout). */
  readonly own: UpdateChannel | null;
  private file: SettingsFile;
  private current: Settings;
  private subs = new Set<() => void>();
  constructor(file: SettingsFile, current: Settings, own: UpdateChannel | null) {
    this.file = file;
    this.current = current;
    this.own = own;
  }

  picked(): UpdateChannel | undefined {
    return this.current.updateChannel;
  }

  /** The channel updates come from; null for a build that reads none. */
  inUse(): UpdateChannel | null {
    return this.own && (this.current.updateChannel ?? this.own);
  }

  /** Picks c, or the build's own for null, and keeps it. */
  set(c: UpdateChannel | null): void {
    if ((this.current.updateChannel ?? null) === c) return;
    const { updateChannel: _was, ...rest } = this.file.read();
    if (c) {
      this.current.updateChannel = c;
      this.file.write({ ...rest, updateChannel: c });
    } else {
      delete this.current.updateChannel;
      this.file.write(rest);
    }
    for (const f of this.subs) f();
  }

  onChange(f: () => void): void {
    this.subs.add(f);
  }
}

/** A channel the daemon asked for: a channel, or null for the build's own; undefined for neither. */
export const askedChannel = (v: unknown): UpdateChannel | null | undefined => (v === null ? null : isChannel(v) ? v : undefined);
