/** The Go client as the native module gives it (modules/handline-link). */
export interface NativeLink {
  /** The joined clusters as JSON; rejects when the Keychain cannot be read, which says nothing of what was joined. */
  clusters(): Promise<string>;
  /** Joins the cluster a pairing link names and picks it: its id. */
  join(link: string): Promise<string>;
  /** With a provider, the system's sign-in sheet for the invite link: the account's email. Without one ('') the email of the sign-in
   * kept for the link, '' for none. */
  inviteSignIn(link: string, provider: '' | 'google' | 'github'): Promise<string>;
  /** Joins, as the invited person named `name`, the cluster of the invite link this phone signed in with, and picks it: its id. */
  inviteJoin(link: string, name: string): Promise<string>;
  /** Drops the sign-in kept for the invite link. */
  inviteDecline(link: string): Promise<void>;
  pick(cluster: string): Promise<void>;
  /** Drops the cluster here; false when its master was not reached and still lists this phone. */
  leave(cluster: string): Promise<boolean>;
  /** Connects to the picked cluster's master and reports the route used. */
  connect(cluster: string): Promise<{ conn: number; way: LinkWay }>;
  send(conn: number, data: string): Promise<void>;
  close(conn: number): void;
  /** OS path availability, or null before evaluation or when a connection may activate the path. */
  networkAvailable(): boolean | null;
  /** Asks iOS once for leave to show notices; after that it says what was decided. */
  askNotices(): Promise<NoticeLeave>;
  noticeLeave(): Promise<NoticeLeave>;
  /** The notice pressed to open the app, once; null when none was. */
  openedNotice(): NoticeTap | null;
  addListener<E extends keyof NativeEvents>(event: E, listener: (e: NativeEvents[E]) => void): { remove(): void };
}

interface NativeEvents {
  message: { conn: number; data: string };
  closed: { conn: number; why: string };
  /** The master removed this phone; the cluster is gone from `clusters`. */
  removed: { cluster: string; name: string };
  /** The phone's path was evaluated or changed, or the app came back. Read networkAvailable for its current value. */
  path: Record<string, never>;
  /** A notice was pressed: openedNotice has it. */
  notice: NoticeTap;
}

export type NoticeLeave = 'granted' | 'denied' | 'undecided';
export type LinkWay = 'direct' | 'relay';

/** What a pressed notice is about: the cluster it came from, its kind (task, comment, prompt, proposal, machine, chat, device_ask, offline_device) and id. */
export interface NoticeTap {
  cluster: string;
  kind: string;
  id: string;
}
