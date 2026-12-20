import { app, BrowserWindow, Notification } from 'electron';
import type { Ports } from '#src/desk.ts';
import type { Own } from '#src/own.ts';

/** The desk's side in Electron: the dock badge and the tray's count, native notices, and the window a notice opens. */
export function deskPorts(o: {
  own: Own;
  background: boolean;
  open: (nav: { screen: string; id: string; event: string } | null) => void;
}): Ports {
  const shown = new Map<string, Notification>();
  return {
    setBadge: (t, n) => {
      o.own.setUnread(n);
      if (app.dock) app.dock.setBadge(t);
      else app.setBadgeCount(n);
    },
    notify: (n, on) => {
      if (o.background) return;
      shown.get(n.id)?.close();
      const notice = new Notification({ title: n.title, body: n.body, silent: n.silent });
      shown.set(n.id, notice);
      notice.on('click', () => {
        on.gone();
        on.click();
      });
      // A notice macOS refuses (Electron's UNNotification needs a signed app) never closes: it is gone at once.
      const gone = () => {
        if (shown.get(n.id) === notice) shown.delete(n.id);
        on.gone();
      };
      notice.on('close', gone);
      notice.on('failed', gone);
      notice.show();
    },
    withdraw: (id) => {
      shown.get(id)?.close();
      shown.delete(id);
    },
    front: () => BrowserWindow.getFocusedWindow() !== null,
    open: (n) => o.open(n.target ? { screen: n.target.screen, id: n.target.id, event: 'notice' } : null),
  };
}
