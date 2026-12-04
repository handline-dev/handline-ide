import { app, Notification, type BrowserWindow } from 'electron';
import { CHANNELS, type Page } from '#src/bridge.ts';
import type { Ports } from '#src/desk.ts';
import type { Own } from '#src/own.ts';

/** The desk's side in Electron: the dock badge and the tray's count, native notices, and the window a notice opens. */
export function deskPorts(o: { own: Own; background: boolean; win: () => BrowserWindow | null; page: Page; show: () => void }): Ports {
  return {
    setBadge: (t, n) => {
      o.own.setUnread(n);
      if (app.dock) app.dock.setBadge(t);
      else app.setBadgeCount(n);
    },
    notify: (n, onClick, silent) => {
      if (o.background) return;
      const notice = new Notification({ title: n.title, body: n.body, silent });
      notice.on('click', onClick);
      notice.show();
    },
    screen: () => ({ focused: !!o.win()?.isFocused(), agent: o.page.agent }),
    open: (n) => {
      o.show();
      const w = o.win();
      if (n.target && w) w.webContents.send(CHANNELS.navigate, { screen: n.target.screen, id: n.target.id, event: n.event });
    },
  };
}
