// The fake daemon's event log: the retained events with their cursors, and what a subscriber resuming from a cursor is owed.
import type { Event as WireEvent } from '@handline/contract';

/** The most events a resume is replayed, as the daemon's: one more is a gap. */
const REPLAY_MAX = 500;

export class EventLog {
  /** The cursor of the newest event. */
  head = 0;
  /** The cursor of the newest event dropped by retention. */
  private floor = 0;
  private events: WireEvent[] = [];
  private retention: number;

  constructor(retention: number) {
    this.retention = retention;
  }

  /** Gives the event its cursor and keeps it, dropping the oldest past the retention. */
  append(e: Omit<WireEvent, 'cursor'>): WireEvent {
    const kept = { cursor: ++this.head, ...e };
    this.events.push(kept);
    while (this.events.length > this.retention) this.floor = this.events.shift()!.cursor;
    return kept;
  }

  /** The wanted events after `since`, or null (the subscriber is told of a gap) when retention dropped some events after it or
   * more than REPLAY_MAX are wanted. */
  after(since: number, wanted: (e: WireEvent) => boolean = () => true): WireEvent[] | null {
    if (since < this.floor) return null;
    const missed = this.events.filter((e) => e.cursor > since && wanted(e));
    return missed.length > REPLAY_MAX ? null : missed;
  }
}
