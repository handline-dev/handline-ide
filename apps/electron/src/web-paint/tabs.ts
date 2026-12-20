// Each web tab's offscreen page and the one window page that shows it. A paint goes to that page as a shared texture (no copy);
// while one is on its way, only the newest paint waits. The last frame sent is kept: a texture page paints nothing when asked to
// (invalidate), so a tab shown again, or in another window, gets that frame at once. A tab no page shows does not paint.

/** An offscreen paint's texture: released once nothing holds it. */
export interface Texture {
  release(): void;
}

/** The part of an offscreen page this drives. */
export interface PaintPage {
  isDestroyed(): boolean;
  startPainting(): void;
  stopPainting(): void;
  setSize(width: number, height: number): void;
  close(): void;
}

/** A window page that shows tabs. */
export interface Shower {
  id: number;
}

export interface PaintDeps<S extends Shower> {
  /** The texture made ready to send; releasing what this returns releases the texture once every process let it go. */
  import(texture: Texture): Texture;
  /** Sends a frame of `tab` to the page; rejects when it did not arrive (a closed page, a timeout). */
  send(to: S, frame: Texture, tab: string): Promise<void>;
}

type Tab<S> = {
  name: string;
  page: PaintPage;
  to: S | null;
  sending: boolean;
  /** The newest paint that came while a frame was on its way. */
  next: Texture | null;
  /** The last frame that arrived. */
  last: Texture | null;
  /** Shown again while a frame was on its way: the last frame goes once more. */
  again: boolean;
};

export class PaintTabs<S extends Shower> {
  private tabs = new Map<string, Tab<S>>();
  private d: PaintDeps<S>;
  constructor(d: PaintDeps<S>) {
    this.d = d;
  }

  /** A new tab's page: shown nowhere, so it paints nothing yet. */
  add(tab: string, page: PaintPage): void {
    this.close(tab);
    page.stopPainting();
    this.tabs.set(tab, { name: tab, page, to: null, sending: false, next: null, last: null, again: false });
  }

  page(tab: string): PaintPage | null {
    return this.tabs.get(tab)?.page ?? null;
  }

  /** The page that shows the tab, if one does. */
  shower(tab: string): S | null {
    return this.tabs.get(tab)?.to ?? null;
  }

  /** The tabs `to` shows. */
  shownIn(to: S): string[] {
    return [...this.tabs].filter(([, t]) => t.to?.id === to.id).map(([tab]) => tab);
  }

  /** `to` shows the tab now (another window's page takes it from the last): it paints, and its last frame goes there at once. */
  show(tab: string, to: S): boolean {
    const t = this.tabs.get(tab);
    if (!t) return false;
    t.to = to;
    t.page.startPainting();
    if (t.sending) t.again = true;
    else if (t.last) void this.send(t, t.last, 'again');
    return true;
  }

  /** No page shows the tab (`from`: only if it is the one that does): it stops painting and keeps its last frame. */
  hide(tab: string, from?: S): void {
    const t = this.tabs.get(tab);
    if (!t || !t.to || (from && t.to.id !== from.id)) return;
    t.to = null;
    t.next?.release();
    t.next = null;
    if (!t.page.isDestroyed()) t.page.stopPainting();
  }

  /** A window page went: every tab it showed is hidden. */
  gone(to: S): void {
    for (const tab of this.shownIn(to)) this.hide(tab, to);
  }

  resize(tab: string, width: number, height: number): boolean {
    const t = this.tabs.get(tab);
    if (!t) return false;
    t.page.setSize(width, height);
    return true;
  }

  /** The tab's page painted. */
  paint(tab: string, texture: Texture): void {
    const t = this.tabs.get(tab);
    if (!t?.to) return texture.release();
    if (t.sending) {
      t.next?.release();
      t.next = texture;
      return;
    }
    const frame = this.imported(texture);
    if (frame) void this.send(t, frame, 'fresh');
  }

  /** The texture made ready to send, or null (released) when it could not be. */
  private imported(texture: Texture): Texture | null {
    try {
      return this.d.import(texture);
    } catch {
      texture.release();
      return null;
    }
  }

  /** The tab goes, its page closed; its textures are released once none is on its way. */
  close(tab: string): void {
    const t = this.tabs.get(tab);
    if (!t) return;
    this.tabs.delete(tab);
    t.to = null;
    t.next?.release();
    t.next = null;
    if (!t.sending) this.drop(t);
    if (!t.page.isDestroyed()) t.page.close();
  }

  /** `fresh`: a new paint, kept as the last frame once it arrived; `again`: the last frame sent again. */
  private async send(t: Tab<S>, frame: Texture, how: 'fresh' | 'again'): Promise<void> {
    const to = t.to!;
    const fresh = how === 'fresh';
    t.sending = true;
    let arrived = false;
    try {
      await this.d.send(to, frame, t.name);
      arrived = true;
    } catch {
      /* the page closed or did not answer: the next paint tries again */
    }
    t.sending = false;
    const open = this.tabs.get(t.name) === t;
    if (fresh && arrived && open) {
      t.last?.release();
      t.last = frame;
    } else if (fresh) frame.release();
    if (!open) return this.drop(t);
    const next = t.next;
    t.next = null;
    const again = t.again;
    t.again = false;
    if (next && !t.to) next.release();
    const newer = next && t.to ? this.imported(next) : null;
    if (newer) return this.send(t, newer, 'fresh');
    // Moved to another page, or shown again, while the frame was on its way: the last frame goes there.
    if (t.to && (t.to !== to || again) && t.last) return this.send(t, t.last, 'again');
  }

  private drop(t: Tab<S>): void {
    t.last?.release();
    t.last = null;
  }
}
