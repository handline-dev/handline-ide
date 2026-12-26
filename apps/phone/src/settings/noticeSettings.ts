import { useEffect, useRef } from 'react';
import { AppState } from 'react-native';
import { useRead, useWrite } from '@handline/app-data';

/** What this phone's notice settings hold now and the one way to change them; each field has the daemon's default until set. */
export type NoticeSettings = {
  level: 'everything' | 'needs_me' | 'nothing' | 'custom';
  kinds: ('allow' | 'decide' | 'review' | 'by_hand' | 'done')[];
  every: 0 | 30 | 45 | 60 | 120 | 180;
  quietDays: number[];
  quietHours: { on: boolean; from: string; to: string };
  /** When a notice opening now would be shown (unix seconds); null when it goes at once. */
  nextAt: number | null;
  /** Notices kept for the next batch. */
  held: number;
};

type Saved = NonNullable<ReturnType<typeof useMine>>;

const phoneZone = () => Intl.DateTimeFormat().resolvedOptions().timeZone;

function useMine() {
  return useRead('devices.list', {}).data?.devices.find((d) => d.current)?.notices;
}

/** This phone's notice settings and `set`, which sends only the fields given; undefined until the daemon has been read. */
export function useNoticeSettings(): { settings: NoticeSettings | undefined; set: (change: SettingsChange) => void } {
  const mine = useMine();
  const write = useWrite('device.notices');
  const set = (change: SettingsChange) => write.mutate({ ...change, tz: phoneZone() });
  return { settings: mine && read(mine), set };
}

export type SettingsChange = Partial<{
  level: NoticeSettings['level'];
  kinds: NoticeSettings['kinds'];
  every: NoticeSettings['every'];
  quiet_days: number[];
  quiet_hours: NoticeSettings['quietHours'];
}>;

function read(n: Saved): NoticeSettings {
  return {
    level: n.level ?? 'needs_me',
    kinds: n.kinds ?? [],
    every: n.every ?? 0,
    quietDays: n.quiet_days ?? [],
    quietHours: n.quiet_hours ?? { on: false, from: '22:00', to: '08:00' },
    nextAt: typeof n.next_at === 'number' ? n.next_at : null,
    held: n.held ?? 0,
  };
}

/** Tells the daemon this phone's time zone when it differs from the one it holds, at start and whenever the app comes back.
 * A zone is sent once; a refused send waits for the app to come back rather than repeating. */
export function useNoticeZone(): void {
  const mine = useMine();
  const write = useWrite('device.notices');
  const sent = useRef<string | undefined>(undefined);
  const held = mine?.tz;
  const known = mine !== undefined;
  useEffect(() => {
    if (!known) return;
    const tell = () => {
      const zone = phoneZone();
      if (!zone || zone === held || zone === sent.current) return;
      sent.current = zone;
      write.mutate({ tz: zone });
    };
    tell();
    const sub = AppState.addEventListener('change', (a) => {
      if (a !== 'active') return;
      sent.current = undefined;
      tell();
    });
    return () => sub.remove();
    // write is the daemon's own and stays while this cluster shows (the board is keyed by it).
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [known, held]);
}
