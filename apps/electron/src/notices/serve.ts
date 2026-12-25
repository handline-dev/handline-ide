// This Mac's notice settings over the bridge: read and changed by the Notifications screen, with the next batch the desk holds for
// (desk.ts, hold.ts).
import type { Fail } from '@handline/app-core/shared';
import { bad, CHANNELS, fromWindow, type Sender } from '#src/bridge.ts';
import { ipcMain, powerMonitor } from 'electron';
import type { SettingsFile } from '#src/mode.ts';
import type { NoticeSettings, NoticesView } from '#src/notices/schedule.ts';
import { NoticeStore, refusalOf } from '#src/notices/store.ts';

type Desk = {
  noticeNext(): NoticesView['notice_next'];
  noticesChanged(): void;
  holdNotices(n: { settings: () => NoticeSettings; changed: () => void }): void;
};

/** Makes the desk follow this Mac's notice settings, and answers the screen's calls: the settings with the next batch, and a change that
 * takes effect at once. `tell` sends the page the view when it changes. */
export function serveNotices<D extends Desk>(desk: D, o: { origin: string; settings: SettingsFile; tell: (v: NoticesView) => void }): D {
  const store = new NoticeStore(o.settings);
  const view = (): NoticesView => ({ ...store.get(), notice_next: desk.noticeNext() });
  desk.holdNotices({ settings: store.get, changed: () => o.tell(view()) });
  powerMonitor.on('resume', () => desk.noticesChanged());
  ipcMain.handle(CHANNELS.notices, (e: Sender): ({ ok: true } & NoticesView) | Fail<'bad_request'> =>
    fromWindow(e, o.origin) ? { ok: true, ...view() } : bad('not from the app window'),
  );
  ipcMain.handle(CHANNELS.setNotices, (e: Sender, arg: unknown): ({ ok: true } & NoticesView) | Fail<'bad_request'> => {
    if (!fromWindow(e, o.origin)) return bad('not from the app window');
    const refused = refusalOf(arg);
    if (refused) return refused;
    store.set(arg as Partial<NoticeSettings>);
    desk.noticesChanged();
    return { ok: true, ...view() };
  });
  return desk;
}
