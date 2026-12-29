// Update automatically: a switch this Mac keeps for itself, on unless turned off, and the one answer to whether an update may start by
// itself now: the switch is on, the app is in Applications and no Handline window is open. A person's press does not ask it.
import type { Settings, SettingsFile } from '#src/mode.ts';

/** What the app is like now. */
export interface AppNow {
  windowOpen: () => boolean;
  misplaced?: () => boolean;
}

export class AutoUpdate {
  private file: SettingsFile;
  private current: Settings;
  private app: AppNow;
  private subs = new Set<() => void>();
  constructor(file: SettingsFile, current: Settings, app: AppNow) {
    this.file = file;
    this.current = current;
    this.app = app;
  }

  on(): boolean {
    return this.current.autoUpdate !== false;
  }

  set(on: boolean): void {
    if (this.on() === on) return;
    this.current.autoUpdate = on;
    this.file.write({ ...this.file.read(), autoUpdate: on });
    this.changed();
  }

  /** Why no update may start by itself now; null when one may. */
  held(): string | null {
    const closed = this.heldClosed();
    if (closed) return closed;
    return this.app.windowOpen() ? 'a window is open' : null;
  }

  /** What holds it with every window closed too. Only a person moves the app, by the offer's Update. */
  heldClosed(): string | null {
    if (!this.on()) return 'automatic updates off';
    return this.app.misplaced?.() ? 'the app is not in Applications' : null;
  }

  onChange(f: () => void): void {
    this.subs.add(f);
  }

  /** The switch or a window changed. */
  changed(): void {
    for (const f of this.subs) f();
  }
}
