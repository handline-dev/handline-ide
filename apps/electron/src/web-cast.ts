// A watched web tab's page as pictures for the daemon: the paint's own picture, or capturePage where nothing painted. No DevTools
// screencast: the debugger is shared with developer tools and the driving agent, which would end each other's screencast.

/** 30 pictures a second: sending the paint's own picture, that costs what capturing anew at 10 did. */
export const GAP_MS = 33;
export const IDLE_MS = 1000;
/** The widest picture sent, in the page's own units; a wider page is scaled down. */
const MAX_WIDTH = 1280;
const QUALITY = 70;
/** The largest picture sent: its base64 stays under the daemon's limit for one call (webtab.frame). */
const MAX_BYTES = 600 * 1024;
/** How long a capture or a send may take before the next paint is pictured anyway. */
const STALL_MS = 5000;

/** p, or a rejection once ms have passed. */
export function within<T>(p: Promise<T>, ms: number): Promise<T> {
  let t: ReturnType<typeof setTimeout> | undefined;
  const late = new Promise<never>((_, reject) => (t = setTimeout(() => reject(new Error('stalled')), ms)));
  return Promise.race([p, late]).finally(() => clearTimeout(t));
}

export interface CastImage {
  isEmpty(): boolean;
  getSize(): { width: number; height: number };
  resize(o: { width: number; quality?: 'good' }): CastImage;
  toJPEG(quality: number): Buffer;
}
/** The part of a page (Electron's WebContents) its pictures use. */
export interface CastPage {
  isDestroyed(): boolean;
  capturePage(): Promise<CastImage>;
  beginFrameSubscription(onlyDirty: boolean, callback: (image: CastImage) => void): void;
  endFrameSubscription(): void;
}
export type Frame = { data: string; width: number; height: number };
export interface CastDeps {
  /** Settles once the daemon took it: the next picture waits for that. */
  send(frame: Frame): Promise<unknown>;
  /** Device pixels per unit of the page's input (the display's scale factor). */
  scale(): number;
  now?: () => number;
  setTimeout?: (f: () => void, ms: number) => unknown;
  clearTimeout?: (t: unknown) => void;
}

/** One watched page's pictures, from start until stop. */
export class PageCast {
  private last = -Infinity;
  private timer: unknown = null;
  private idle: unknown = null;
  private busy = false;
  private again = false;
  /** The last paint's picture not yet taken. */
  private painting: CastImage | null = null;
  private stopped = false;
  private sent: Buffer | null = null;
  private page: CastPage;
  private d: Required<CastDeps>;
  constructor(page: CastPage, d: CastDeps) {
    this.page = page;
    this.d = { now: () => performance.now(), setTimeout, clearTimeout: (t) => clearTimeout(t as never), ...d };
  }

  /** The first picture at once (a still page paints nothing), then one after each paint. */
  start(): void {
    const onlyDirty = false; // the whole page, so the paint's own picture is the one sent
    this.page.beginFrameSubscription(onlyDirty, (image) => {
      this.painting = image;
      this.painted();
    });
    this.painted();
  }

  /** A new watcher: the picture is sent again, changed or not. */
  refresh(): void {
    this.sent = null;
    this.painted();
  }

  stop(): void {
    if (this.stopped) return;
    this.stopped = true;
    if (this.timer !== null) this.d.clearTimeout(this.timer);
    if (this.idle !== null) this.d.clearTimeout(this.idle);
    this.timer = this.idle = null;
    if (this.page.isDestroyed()) return;
    this.page.endFrameSubscription();
  }

  private painted(): void {
    if (this.stopped) return;
    if (this.idle !== null) this.d.clearTimeout(this.idle);
    this.idle = null;
    if (this.busy || this.timer !== null) {
      this.again = true;
      return;
    }
    const wait = this.last + GAP_MS - this.d.now();
    if (wait <= 0) return void this.shoot();
    this.timer = this.d.setTimeout(() => {
      this.timer = null;
      void this.shoot();
    }, wait);
  }

  private async shoot(): Promise<void> {
    if (this.stopped || this.page.isDestroyed()) return;
    this.busy = true;
    this.again = false;
    this.last = this.d.now();
    let settled = false;
    try {
      const painted = this.painting;
      this.painting = null;
      const image = painted ?? (await within(this.page.capturePage(), STALL_MS));
      const shot = this.frame(image);
      if (shot && !this.stopped) {
        await within(this.d.send(shot.frame), STALL_MS);
        this.sent = shot.jpeg; // only once taken: a picture that did not go is sent again
      }
      // A paint's picture that went needs no idle capture: the same view encodes differently when captured, and would go twice.
      settled = !!painted && !image.isEmpty();
    } catch {
      // a page gone or stalled, or a frame the daemon did not take: the next paint tries again
    } finally {
      this.busy = false;
    }
    if (this.again) return this.painted();
    if (!this.stopped && !settled)
      this.idle = this.d.setTimeout(() => {
        this.idle = null;
        this.painted();
      }, IDLE_MS);
  }

  /** The picture in the page's units, null when it is blank or the same as the last one sent. */
  private frame(img: CastImage): { frame: Frame; jpeg: Buffer } | null {
    if (img.isEmpty()) return null;
    const px = img.getSize();
    const scale = this.d.scale() || 1;
    const width = Math.max(1, Math.round(px.width / scale));
    const height = Math.max(1, Math.round(px.height / scale));
    let fit = width < px.width || width > MAX_WIDTH ? img.resize({ width: Math.min(width, MAX_WIDTH), quality: 'good' }) : img;
    let jpeg = fit.toJPEG(QUALITY);
    // one call carries one frame, and the daemon reads at most MAX_BYTES of it: a page too detailed for that is sent smaller
    for (let quality = QUALITY - 20; jpeg.length > MAX_BYTES && quality >= 30; quality -= 20) jpeg = fit.toJPEG(quality);
    while (jpeg.length > MAX_BYTES && fit.getSize().width > 160) {
      fit = fit.resize({ width: Math.round(fit.getSize().width * 0.7), quality: 'good' });
      jpeg = fit.toJPEG(30);
    }
    if (jpeg.length > MAX_BYTES || this.sent?.equals(jpeg)) return null;
    return { frame: { data: jpeg.toString('base64'), width, height }, jpeg };
  }
}
