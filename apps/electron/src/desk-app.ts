import { app, BrowserWindow, Notification } from 'electron';
import type { DaemonClient } from '@handline/client';
import { Desk, type Feed, type Ports } from '#src/desk.ts';
import { untilUp } from '#src/clusters.ts';
import type { SettingsFile } from '#src/mode.ts';
import { serveNotices } from '#src/notices/serve.ts';
import type { NoticesView } from '#src/notices/schedule.ts';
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

/** The desk of this Mac: its badge and notices, which follow this Mac's own notice settings. It starts once the daemon answers (`up` runs then),
 * and `joins` is given the call that counts the joined clusters' too, once it is up. */
export function startDesk(o: {
  client: DaemonClient;
  ports: Ports;
  masters: () => Feed[];
  notices: { origin: string; settings: SettingsFile; tell: (v: NoticesView) => void };
  up: () => void;
  joins: (sync: () => void) => void;
}): void {
  const desk = serveNotices(new Desk(o.client, o.ports, o.masters), o.notices);
  // The client reconnects once it has been up; a daemon that is down at launch is retried here.
  void (async () => {
    await untilUp(() => o.client.start());
    o.up();
    await untilUp(() => desk.start());
    o.joins(() => desk.sync());
    desk.sync();
  })();
}
