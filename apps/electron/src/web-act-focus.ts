// Has a web tab's page act as if it had the focus while an agent, or a watch's holder, acts on it: a field or menu that closes as the
// focus leaves stays open meanwhile. Only while they act: the page takes no blur then, so it would look focused wherever the person is.
import type { Outside } from '#src/web-hold.ts';

interface DrivenPage {
  readonly id: number;
  isDestroyed(): boolean;
  debugger: { sendCommand(method: string, params?: object): Promise<unknown> };
}

/** How long after the last command the page still acts focused, its connection or watch open: as long as the agent's cursor shows
 * undimmed (IDLE_MS in apps/web's webAgents.ts). */
export const ACT_MS = 10_000;

/** Each page acting focused, with what ends it for each who acts on it. */
const acting = new Map<DrivenPage, Set<() => void>>();

export interface FocusActs {
  /** Gives the page a command. From an input on it acts focused; another command only keeps it so. */
  run<T>(command: 'input' | 'other', give: () => Promise<T>): Promise<T>;
  end(): void;
}

/** One who drives the page, through `lease`. */
export function focusActs(page: DrivenPage, lease: { held(): boolean }): FocusActs {
  let timer: ReturnType<typeof setTimeout> | undefined;
  let running = 0;
  const focus = (enabled: boolean) => {
    if (lease.held() && !page.isDestroyed())
      void page.debugger.sendCommand('Emulation.setFocusEmulationEnabled', { enabled }).catch(() => undefined);
  };
  const end = () => {
    clearTimeout(timer);
    const all = acting.get(page);
    if (!all?.delete(end) || all.size) return;
    acting.delete(page);
    focus(false);
  };
  const start = () => {
    const all = acting.get(page) ?? new Set();
    acting.set(page, all);
    if (!all.has(end)) focus(true);
    all.add(end);
  };
  const run = async <T>(command: 'input' | 'other', give: () => Promise<T>): Promise<T> => {
    if (command === 'input') start();
    clearTimeout(timer);
    running++;
    try {
      return await give();
    } finally {
      running--;
      if (!running && acting.get(page)?.has(end)) {
        timer = setTimeout(end, ACT_MS);
        timer.unref?.();
      }
    }
  };
  return { run, end };
}

/** Where the person last pressed or typed: a page's id, the app window itself, or out of the app. */
let last: number | 'window' | 'away' = 'away';

/** The person is in `page` now, null for the app window itself or another app: every other page takes its blur. Of their keys only the
 * first in a place says they came there: what an agent opened stays open while they write. */
export function personIn(page: { id: number } | null, by: Outside): void {
  const at = page?.id ?? (by === 'away' ? 'away' : 'window');
  const stays = by === 'key' && at === last;
  last = at;
  if (stays) return;
  for (const [p, ends] of [...acting]) if (p.id !== at) for (const end of [...ends]) end();
}
