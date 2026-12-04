import { RpcError, type DaemonClient, type Event } from '@handline/client';
import { badgeText, noticeFor, suppressed, type Notice } from '#src/notices.ts';

/** The part of the client the desk uses. */
export type Feed = Pick<DaemonClient, 'onEvent' | 'onGap' | 'onState' | 'subscribe' | 'call' | 'state'>;

/** What the shell does with the daemon's news; Electron's side is injected so this runs under node. */
export interface Ports {
  /** `text` is the badge ('99+' past two digits), `count` the exact number the tray line shows. */
  setBadge(text: string, count: number): void;
  /** `silent`: no system sound. */
  notify(n: Notice, onClick: () => void, silent: boolean): void;
  screen(): { focused: boolean; agent: string | null };
  /** A notice was clicked: show the window, and take the page to the notice's target if it has one. */
  open(n: Notice): void;
}

/** The setting that turns off the desktop notice for each notifications event; an event not listed (a proposal) has no switch. */
const PUSH_KEY = {
  prompt_asked: 'push_prompt_asked',
  task_done: 'push_task_done',
  stall: 'push_stall',
  account_out: 'push_account_out',
} as const;

/** Keeps the badge on the founder's turn, the daemon's count summed over this Mac's daemon and every joined cluster's master, as the
 * sidebar shows it, and raises one native notice per notifications event of this Mac's daemon. */
export class Desk {
  private client: Feed;
  private ports: Ports;
  private masters: () => Feed[];
  private off: (() => void)[] = [];
  private seen = new Set<number>();
  /** The masters this desk listens to, and each daemon's last count, kept while it does not answer. */
  private heard = new WeakSet<Feed>();
  private counts = new WeakMap<Feed, number>();
  /** The newest refresh: an older one that answers later sets no badge. */
  private asked = 0;
  constructor(client: Feed, ports: Ports, masters: () => Feed[] = () => []) {
    this.client = client;
    this.ports = ports;
    this.masters = masters;
  }

  /** Safe to call again after it threw: the handlers are added once, the subscription is asked for again. */
  async start(): Promise<void> {
    if (!this.off.length) this.listen();
    await this.client.subscribe(['for_you', 'notifications']);
    // A daemon that does not serve proposals yet refuses the topic; that must not take the badge and the other notices with it.
    await this.client.subscribe(['proposals']).catch((e) => {
      if (!(e instanceof RpcError && e.code === 'bad_request')) throw e;
    });
    await this.refresh();
  }

  private listen(): void {
    this.off.push(
      this.client.onEvent((e) => {
        if (e.topic === 'for_you') void this.refresh();
        if (e.topic === 'notifications' || e.topic === 'proposals') this.raise(e);
      }),
    );
    this.off.push(...this.counted(this.client));
  }

  /** A daemon's count is read again on its for_you events, and on a reconnect or a dropped history, which can change it unseen. */
  private counted(f: Feed): (() => void)[] {
    return [
      f.onGap(() => void this.refresh()),
      f.onState((s) => {
        if (s === 'open') void this.refresh();
      }),
    ];
  }

  /** Listens to each master not heard yet (a cluster joined since), and counts again. Called when the joined clusters change. */
  sync(): void {
    for (const m of this.masters()) {
      if (this.heard.has(m)) continue;
      this.heard.add(m);
      this.off.push(
        m.onEvent((e) => {
          if (e.topic === 'for_you') void this.refresh();
        }),
        ...this.counted(m),
      );
      void m.subscribe(['for_you']).catch(() => undefined); // the client subscribes it again on each reconnect
    }
    void this.refresh();
  }

  stop(): void {
    for (const f of this.off) f();
    this.off = [];
  }

  async refresh(): Promise<void> {
    const mine = ++this.asked;
    const n = (await Promise.all([this.client, ...this.masters()].map((f) => this.countOf(f)))).reduce((a, b) => a + b, 0);
    if (mine === this.asked) this.ports.setBadge(badgeText(n), n);
  }

  /** The daemon's count of the founder's turn: while it is not connected (a call would wait for it), its last one; once closed (a cluster
   *  left, a device revoked), none. */
  private async countOf(f: Feed): Promise<number> {
    if (f.state === 'closed') return 0;
    if (f.state !== 'open') return this.counts.get(f) ?? 0;
    try {
      const n = (await f.call('requests.view', { decided_limit: 1 })).counts.turn;
      this.counts.set(f, n);
      return n;
    } catch {
      return this.counts.get(f) ?? 0;
    }
  }

  private raise(e: Event): void {
    const n = noticeFor(e);
    if (!n || this.seen.has(e.cursor)) return;
    this.seen.add(e.cursor);
    const screen = this.ports.screen();
    if (suppressed(n, screen)) return;
    const key = PUSH_KEY[n.event as keyof typeof PUSH_KEY];
    void this.values().then((v) => {
      if (key && v[key] === false) return;
      if (v.push_only_away === true && screen.focused) return;
      this.ports.notify(n, () => this.ports.open(n), v.push_sound === false);
    });
  }

  /** Read at each notice, so a switch turned off in the page holds back the next one; a daemon that does not answer or has no key raises it as before. */
  private async values(): Promise<Record<string, unknown>> {
    try {
      return (await this.client.call('settings.get', {})).values ?? {};
    } catch {
      return {};
    }
  }
}
