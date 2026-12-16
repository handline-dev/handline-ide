/** The Go client as the native module gives it (modules/handline-link). */
export interface NativeLink {
  /** The joined clusters as JSON; rejects when the Keychain cannot be read, which says nothing of what was joined. */
  clusters(): Promise<string>;
  /** Joins the cluster a pairing link names and picks it: its id. */
  join(link: string): Promise<string>;
  pick(cluster: string): Promise<void>;
  /** Drops the cluster here; false when its master was not reached and still lists this phone. */
  leave(cluster: string): Promise<boolean>;
  /** Connects to the cluster's master: the connection's id. Rejects when it is not the picked one. */
  connect(cluster: string): Promise<number>;
  send(conn: number, data: string): Promise<void>;
  close(conn: number): void;
  addListener<E extends keyof NativeEvents>(event: E, listener: (e: NativeEvents[E]) => void): { remove(): void };
}

interface NativeEvents {
  message: { conn: number; data: string };
  closed: { conn: number; why: string };
  /** The master removed this phone; the cluster is gone from `clusters`. */
  removed: { cluster: string; name: string };
  /** The phone's network changed, or the app came back. */
  path: Record<string, never>;
}
