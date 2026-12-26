import type { DaemonClient, Event } from '@handline/client';
import { NoticeHold, type Batch, type HoldClock } from '#src/notices/hold.ts';
import type { NoticeSettings } from '#src/notices/schedule.ts';
import { badgeText, noticeOf, withdrawOf, type Notice } from '#src/notices.ts';

/** The count of the founder's turn an event says: an item's opening or closing carries it, and a change its Requests counts; null when it
 *  says none. */
function turnOf(e: Event): number | null {
  const d = (e.data ?? {}) as { count?: unknown; requests?: { view?: { counts?: { turn?: unknown } } } };
  const n = e.type === 'for_you.changed' ? d.requests?.view?.counts?.turn : d.count;
  return typeof n === 'number' ? n : null;
}

/** The daemon holds "every agent has stopped" back this long after they went still (settled.get), and says so only then; the instant the
 * Mac may release a batch is the stillness's start plus it. */
const SETTLED_AFTER_MS = 2 * 60_000;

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
  /** How many counts each daemon's events have told: a read answering after one of them is older than it. */
  private told = new WeakMap<Feed, number>();
  /** The newest refresh: an older one that answers later sets no badge. */
  private asked = 0;
  /** Each daemon's last answer to "has every agent stopped", by board: the instant they had been still long enough, in epoch milliseconds. */
  private calm = new Map<string, number>();
  /** How many times each board's daemon has said it: a read sent before one of them is older than it and is not taken. */
  private said = new Map<string, number>();
  /** What this Mac says about its notices; none: every notice is shown at once. */
  private hold: NoticeHold | null = null;
  constructor(client: Feed, ports: Ports, masters: () => Feed[] = () => []) {
    this.client = client;
    this.ports = ports;
    this.masters = masters;
  }

  /** From here the notices follow this Mac's own settings: the kinds its level lets through, held for the next slot of its clock. */
  holdNotices(notices: { settings: () => NoticeSettings; changed?: () => void; clock?: HoldClock; tz?: () => string }): void {
    this.hold = new NoticeHold({
      ...notices,
      calm: (boards) => this.calmOf(boards),
      release: (b) => this.releaseBatch(b),
      dropped: (ids) => ids.forEach((id) => this.shown.delete(id)),
    });
  }

  /** When every one of these boards' daemons had been still long enough; null while one is busy, not heard from, or too old to say. */
  private calmOf(boards: string[]): number | null {
    let at = 0;
    for (const b of boards) {
      const c = this.calm.get(b);
      if (c === undefined) return null;
      at = Math.max(at, c);
    }
    return boards.length > 0 ? at : null;
  }

  /** A daemon's answer to settled.get, or its for_you.settled event: what is held is placed again, for it may go out now or wait again. */
  private settledBy(board: string, d: { settled?: unknown; settled_since?: unknown } | null): void {
    const since = d?.settled === true && typeof d.settled_since === 'number' ? d.settled_since : null;
    if (since === null) this.calm.delete(board);
    else this.calm.set(board, since * 1000 + SETTLED_AFTER_MS);
    this.said.set(board, (this.said.get(board) ?? 0) + 1);
    this.hold?.rearm();
  }

  private async readSettled(f: Feed, board: string): Promise<void> {
    if (!this.hold || f.state !== 'open') return; // nothing is held for a batch, so nothing waits on it
    const told = this.said.get(board);
    try {
      const answer = await f.call('settled.get', {});
      if (told === this.said.get(board)) this.settledBy(board, answer);
    } catch {
      this.calm.delete(board); // a daemon that does not know settled.get: its notices keep their slots
    }
  }

  /** The notice settings changed, or the Mac woke: what is held waits for its new time. */
  noticesChanged(): void {
    this.hold?.rearm();
  }

  /** When the next batch shows and how many wait for it. */
  noticeNext(): { next_at: string | null; waiting: number } {
    return this.hold?.next() ?? { next_at: null, waiting: 0 };
  }

  /** The held notices go out as one, in place of the last batch; with a window in front they are not shown, as a notice then is not. */
  private releaseBatch(b: Batch): void {
    if (this.ports.front()) return;
    const n: Notice = { id: 'batch', title: b.title, body: b.body, silent: false, kind: null, target: { screen: 'requests', id: '' } };
    this.ports.notify(n, { click: () => this.ports.open(n), gone: () => undefined });
  }

  /** Safe to call again after it threw: the handlers are added once, the subscription is asked for again. */
  async start(): Promise<void> {
    if (!this.off.length) this.listen();
    await this.client.subscribe(['for_you']);
    await this.refresh();
    await this.readSettled(this.client, 'own');
  }

  private listen(): void {
    this.off.push(
      this.client.onEvent((e) => {
        if (e.topic === 'for_you') this.heardFor(e, 'own', this.client);
      }),
    );
    this.off.push(...this.counted(this.client, 'own'));
  }

  /** A daemon's count is read again on its for_you events, and on a reconnect or a dropped history, which can change it unseen. */
  private counted(f: Feed, board: string): (() => void)[] {
    return [
      f.onGap(() => {
        void this.refresh();
        void this.readSettled(f, board);
      }),
      f.onState((s) => {
        if (s === 'open') {
          void this.refresh();
          void this.readSettled(f, board);
        } else this.settledBy(board, null);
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
          if (e.topic === 'for_you') this.heardFor(e, board, m);
        }),
        ...this.counted(m, board),
      );
      void m.subscribe(['for_you']).catch(() => undefined); // the client subscribes it again on each reconnect
      void this.readSettled(m, board);
    }
    void this.refresh();
  }

  stop(): void {
    for (const f of this.off) f();
    this.off = [];
    this.hold?.stop();
  }

  async refresh(): Promise<void> {
    const mine = ++this.asked;
    await Promise.all([this.client, ...this.masters()].map((f) => this.countOf(f)));
    if (mine === this.asked) this.show();
  }

  /** The badge from each daemon's last count. */
  private show(): void {
    const all = [this.client, ...this.masters()].reduce((sum, x) => sum + (x.state === 'closed' ? 0 : (this.counts.get(x) ?? 0)), 0);
    this.ports.setBadge(badgeText(all), all);
    if (all === 0 && this.hold) this.ports.withdraw('batch');
  }

  /** A daemon's count as its event says it; a read of it sent before keeps it. */
  private tally(f: Feed, n: number): void {
    this.counts.set(f, n);
    this.told.set(f, (this.told.get(f) ?? 0) + 1);
    this.show();
  }

  /** The daemon's count of the founder's turn: while it is not connected (a call would wait for it), its last one; once closed (a cluster
   *  left, a device revoked), none. */
  private async countOf(f: Feed): Promise<number> {
    if (f.state === 'closed') return 0;
    if (f.state !== 'open') return this.counts.get(f) ?? 0;
    try {
      const told = this.told.get(f);
      const n = (await f.call('requests.view', { decided_limit: 1 })).counts.turn;
      if (told === this.told.get(f)) this.counts.set(f, n);
      return n;
    } catch {
      return this.counts.get(f) ?? 0;
    }
  }

  /** `board` keys the notice ids; a master's notice opens only the window, since its numbers would open this Mac's items. */
  private heardFor(e: Event, board: string, f: Feed): void {
    if (e.type === 'for_you.settled') {
      this.settledBy(board, e.data);
      return;
    }
    if (e.type !== 'for_you.notice') {
      const n = turnOf(e);
      if (n === null) void this.refresh();
      else this.tally(f, n);
    }
    const gone = withdrawOf(e);
    if (gone !== null) {
      this.hold?.withdraw(`${board}|${gone}`);
      if (this.shown.delete(`${board}|${gone}`)) this.ports.withdraw(`${board}|${gone}`);
    }
    const got = noticeOf(e);
    if (!got) return;
    const n: Notice = { ...got, id: `${board}|${got.id}`, target: board === 'own' ? got.target : null };
    const says = `${n.title}\n${n.body}`;
    if (this.shown.get(n.id) === says || this.ports.front()) return;
    const verdict = this.hold?.admit(n.id, n.kind, board) ?? 'now';
    if (verdict === 'drop') return;
    this.shown.set(n.id, says);
    if (verdict === 'held') return;
    this.ports.notify(n, {
      click: () => this.ports.open(n),
      gone: () => {
        if (this.shown.get(n.id) === says) this.shown.delete(n.id);
      },
    });
  }
}
