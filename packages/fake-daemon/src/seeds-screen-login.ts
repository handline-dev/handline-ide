// A seed for a browser its agent holds while it waits for the person to log in on the page.
import type { FakeDaemon } from '#src/daemon.ts';

const ARCH = 'handline.architect'; // local-ref-ok

export const SCREEN_LOGIN_SEEDS: Record<string, (d: FakeDaemon) => void> = {
  /** The architect holds its browser and waits for the person to log in on the page. */
  'screen-login': (d) => {
    const s = d.sessions.get(ARCH)!;
    s.fx.view = {
      ...s.fx.view,
      screens: [
        {
          source: 'browser',
          in_use: true,
          url: 'https://appstoreconnect.example.com',
          title: 'App Store Connect',
          needs: 'login',
          needs_for: 'Sign in to App Store Connect',
        },
      ],
    };
  },
};
