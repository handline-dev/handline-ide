// Seeds for a Mac app's window its agent controls: live, and stopped by the person.
import type { FakeDaemon } from '#src/daemon.ts';

const ARCH = 'handline.architect'; // local-ref-ok

const window = (d: FakeDaemon, more: { in_use: boolean; stopped?: string }) => {
  const s = d.sessions.get(ARCH)!;
  s.fx.view = {
    ...s.fx.view,
    screens: [{ source: 'window', app: 'TextEdit', title: 'Untitled', machine: 'Studio Mac mini', ...more }],
  };
};

export const SCREEN_WINDOW_SEEDS: Record<string, (d: FakeDaemon) => void> = {
  /** The architect controls a TextEdit window: the chat shows it small, the Agent screen tab large. */
  'screen-window': (d) => {
    window(d, { in_use: true });
    d.screens.busy = { agent: ARCH, source: 'window' };
  },
  /** The person stopped the architect's use of the window. */
  'screen-window-stopped': (d) => window(d, { in_use: false, stopped: new Date(Date.now() - 60_000).toISOString() }),
};
