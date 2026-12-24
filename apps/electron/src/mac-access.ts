// This Mac's privacy grant the app needs (Screen Recording), read from macOS itself, and Fix for a missing one: it asks
// macOS again and opens the System Settings pane. The app is signed ad hoc, so an update drops the Screen Recording grant while its switch
// may still look on: Fix forgets the old entry (tccutil), lists the app anew (a capture request) and opens the pane.
import type { Fail } from '@handline/app-core/shared';
import { fromWindow, type Sender } from '#src/bridge.ts';

export type Access = 'screen' | 'accessibility';
export const ACCESS: readonly Access[] = ['screen', 'accessibility'];
/** What Fix takes: the grants read here, and notifications, whose state the page reads itself. */
export type Fixable = Access | 'notifications';

export interface AccessDeps {
  platform: string;
  /** The running app's bundle id; null when unpackaged, where a reset would hit the installed app's grant. */
  bundleId: string | null;
  /** The grants as Handline Computer Use holds them (its own answer); null when this build carries no helper, or the Mac is locked and says no for everything. */
  helperGrants(): Promise<Record<Access, boolean> | null>;
  /** Opens the helper's grant window on that grant; false when this build carries no helper. */
  openHelper(a: Access): Promise<boolean>;
  /** macOS's own answer for this app's Screen Recording, the answer where there is no helper. */
  granted(a: 'screen'): boolean;
  /** Asks macOS for it, which lists the app in its pane. */
  request(a: 'screen'): Promise<void>;
  run(file: string, args: string[]): Promise<void>;
  openExternal(url: string): Promise<void>;
}

const PANE: Record<Fixable, string> = {
  notifications: 'x-apple.systempreferences:com.apple.Notifications-Settings.extension',
  screen: 'x-apple.systempreferences:com.apple.preference.security?Privacy_ScreenCapture',
  accessibility: 'x-apple.systempreferences:com.apple.preference.security?Privacy_Accessibility',
};

const bad = (message: string): Fail<'bad_request'> => ({ ok: false, code: 'bad_request', message });
const isFixable = (v: unknown): v is Fixable => v === 'notifications' || ACCESS.some((a) => a === v);

export class MacAccess {
  private origin: string;
  private d: AccessDeps;
  constructor(origin: string, d: AccessDeps) {
    this.origin = origin;
    this.d = d;
  }

  /** Each grant as the helper holds it; with no helper, only this app's Screen Recording; none off a Mac or while the Mac is locked. */
  async read(e: Sender): Promise<{ ok: true; access: Partial<Record<Access, boolean>> } | Fail<'bad_request'>> {
    if (!fromWindow(e, this.origin)) return bad('not from the app window');
    if (this.d.platform !== 'darwin') return { ok: true, access: {} };
    const helper = await this.d.helperGrants().catch(() => null);
    return { ok: true, access: helper ?? { screen: this.d.granted('screen') } };
  }

  async fix(e: Sender, arg: unknown): Promise<{ ok: true } | Fail<'bad_request'>> {
    if (!fromWindow(e, this.origin)) return bad('not from the app window');
    const a = (arg as { access?: unknown } | null)?.access;
    if (!isFixable(a)) return bad('fix takes { access: screen | accessibility | notifications }');
    if (this.d.platform !== 'darwin') return bad('only on a Mac');
    if (a !== 'notifications' && (await this.d.openHelper(a).catch(() => false))) return { ok: true };
    if (a === 'accessibility') return bad('this build carries no Handline Computer Use');
    if (a === 'screen' && this.d.bundleId) await this.d.run('tccutil', ['reset', 'ScreenCapture', this.d.bundleId]).catch(() => undefined);
    if (a !== 'notifications') await this.d.request(a).catch(() => undefined);
    try {
      await this.d.openExternal(PANE[a]);
    } catch (err) {
      return bad(`System Settings did not open: ${err instanceof Error ? err.message : String(err)}`);
    }
    return { ok: true };
  }
}
