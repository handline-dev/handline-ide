import type { DaemonClient, Event } from '@handline/client';
import { badgeText, noticeOf, withdrawOf, type Notice } from '#src/notices.ts';

/** The part of the client the desk uses. */
export type Feed = Pick<DaemonClient, 'onEvent' | 'onGap' | 'onState' | 'subscribe' | 'call' | 'state'>;

/** What the shell does with the daemon's news; Electron's side is injected so this runs under node. */
export interface Ports {
  /** `text` is the badge ('99+' past two digits), `count` the exact number the tray line shows. */
  setBadge(text: string, count: number): void;
  /** Shows the notice, in place of one shown under its id; `gone` runs when it closes by any means. */
  notify(n: Notice, on: { click: () => void; gone: () => void }): void;
  /** Takes down the notice shown under this id, if any. */
  withdraw(id: string): void;
  /** A Handline window is in front. */
  front(): boolean;
  /** A notice was clicked: show the window, and take the page to the notice's target if it has one. */
  open(n: Notice): void;
}

/** Keeps the badge on the founder's turn, the daemon's count summed over this Mac's daemon and every joined cluster's master, as the
 * sidebar shows it, and shows the daemon's notices from all of them, one per notice id, while no Handline window is in front. */
export class Desk {
  private client: Feed;
  private ports: Ports;
  private masters: () => Feed[];
  private off: (() => void)[] = [];
  /** What each shown notice says, by id: the same notice again (a replay, a second board) is not shown twice. */
  private shown = new Map<string, string>();
  /** The masters this desk listens to, and each daemon's last count, kept while it does not answer. */
  private heard = new WeakSet<Feed>();
  private boards = 0;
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
    await this.client.subscribe(['for_you']);
    await this.refresh();
  }

  private listen(): void {
    this.off.push(
      this.client.onEvent((e) => {
        if (e.topic === 'for_you') this.heardFor(e, 'own');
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
      // A master's own key for its notices: its task and proposal numbers are not this Mac's.
      const board = `m${++this.boards}`;
      this.off.push(
        m.onEvent((e) => {
          if (e.topic === 'for_you') this.heardFor(e, board);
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

  /** `board` keys the notice ids; a master's notice opens only the window, since its numbers would open this Mac's items. */
  private heardFor(e: Event, board: string): void {
    if (e.type !== 'for_you.notice') void this.refresh();
    const gone = withdrawOf(e);
    if (gone !== null && this.shown.delete(`${board}|${gone}`)) this.ports.withdraw(`${board}|${gone}`);
    const got = noticeOf(e);
    if (!got) return;
    const n: Notice = { ...got, id: `${board}|${got.id}`, target: board === 'own' ? got.target : null };
    const says = `${n.title}\n${n.body}`;
    if (this.shown.get(n.id) === says || this.ports.front()) return;
    this.shown.set(n.id, says);
    this.ports.notify(n, {
      click: () => this.ports.open(n),
      gone: () => {
        if (this.shown.get(n.id) === says) this.shown.delete(n.id);
      },
    });
  }
}
