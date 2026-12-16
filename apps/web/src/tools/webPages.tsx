// A web tab's page lives in one layer over the app, not in its tab, so moving the tab does not reload it: it follows its tab's slot
// box each frame, hides while no slot shows it, and goes once no layout has the tab (sweepTabState). An agent's tab opens at once.
import type { ShellWebTabNotice } from '@handline/app-core/shared';
import { listeners } from '#src/persist/store.ts';
import { useContext, useEffect, useEffectEvent, useRef, useSyncExternalStore, type ReactNode } from 'react';
import { shell } from '#src/shell.ts';
import { windowFocus } from '#src/theme.ts';
import { PaneTakes } from '#src/layout/openTab.tsx';
import { WebDrive } from '#src/tools/WebDrive.tsx';
import { askedOn, awayEnded, hiding, keptClosing, webAgents } from '#src/tools/webAgents.ts';
import { newId } from '#src/layout/tree.ts';
import { heldHere, hereFailed, takeGiven } from '#src/tools/webHere.ts';
import { setRemote, usePartition, type On } from '#src/tools/webSession.ts';
import { webSizes } from '#src/tools/webSizes.ts';
import { webTitles } from '#src/tools/webTitles.ts';
import { followLive } from '#src/tools/webLive.ts';
import { layerZ, MARKS, sized, STYLE, UNLAID } from '#src/tools/webBox.ts';
import { barKeys, linkOpens, pagePresses } from '#src/tools/webLinks.ts';
import { toast } from '#src/ui/toast.tsx';
import { settingsOpen } from '#src/settings/open.ts';

/** React drops a bare `allowpopups` on <webview>, and without it every new-window link, download ones too, does nothing. */
const POPUPS: Record<string, string> = { allowpopups: '' };

/** What the app calls on a <webview> (Electron's element). */
type Webview = HTMLElement & {
  goBack(): void;
  goForward(): void;
  reload(): void;
  stop(): void;
  findInPage(text: string, o: { forward: boolean; findNext: boolean }): number;
  stopFindInPage(action: 'clearSelection'): void;
  loadURL(url: string): Promise<void>;
  getURL(): string;
  getWebContentsId(): number;
};
/** What draws. */
type Page = {
  tab: string;
  /** The address it loads. */
  url: string;
  /** The one its tab asked for. */
  asked: string;
  /** For an iframe, its reloads: each is a new iframe. */
  reload: number;
  /** The machine of the agent the tab was opened from, undefined until it is known. */
  on: On | null | undefined;
  /** The page was made anew for this address on this machine, for an agent going there (blank) or having gone there by itself: its
   * session goes by these until the tab is asked for another address. */
  by?: { url: string; on: On | null };
  /** The machine of the agent that went on in the page as it is, which may have moved since. */
  now?: On | null;
};
/** The page an agent's tab starts on: the agent goes to its address itself. */
const BLANK = 'about:blank';

const WEBVIEW = !!shell()?.webview;
const pages = new Map<string, Page>();
/** Read each frame, not drawn: the slots showing each tab (the newest last) and each page's element. */
const slots = new Map<string, HTMLElement[]>();
const els = new Map<string, HTMLElement>();
/** Each page's marks layer (an agent's glow and pointer), laid over it the same way. */
const marks = new Map<string, HTMLElement>();
/** The webtab_open each new tab answers on its first webTab call. */
const opens = new Map<string, string>();
let list: Page[] = [];
const { emit, subscribe } = listeners();
const changed = () => {
  list = [...pages.values()];
  emit();
};
const snapshot = () => list;
/** The machine the page's session goes by: the agent's that went there, else the tab's. */
const machineOf = (p: Page) => (p.by ? p.by.on : p.on);
/** The machine whose localhost the page may go on to. */
const nowOn = (p: Page) => (p.now === undefined ? machineOf(p) : p.now);

/** The address a tab's page was asked for, which its tab opens with again so the page goes on where it is. */
export const webAsked = (tab: string) => pages.get(tab)?.asked ?? null;
/** The tabs with a page here. */
export const webPageTabs = () => [...pages.keys()];
/** The tabs the person closed, whose agent the shell tells as their page goes. */
const closedByPerson = new Set<string>();

/** Drops the pages of tabs not among `tabs`; `byPerson`: the person closed them. */
export function dropWebPages(tabs: ReadonlySet<string>, { byPerson }: { byPerson: boolean }) {
  const gone = [...pages.keys()].filter((t) => !tabs.has(t));
  for (const t of gone) {
    if (byPerson) closedByPerson.add(t);
    pages.delete(t);
    setRemote(t, { remote: false });
  }
  if (gone.length) changed();
  webAgents.forget(gone);
  webTitles.forget(gone);
}

/** Back, forward, reload and the id to capture the tab's page by. Back and forward reach an iframe's history on the app's origin only. */
export function webPage(tab: string) {
  const el = () => els.get(tab) ?? null;
  return {
    go(go: 'back' | 'forward') {
      if (WEBVIEW) {
        const w = el() as Webview | null;
        return go === 'back' ? w?.goBack() : w?.goForward();
      }
      try {
        (el() as HTMLIFrameElement | null)?.contentWindow?.history.go(go === 'back' ? -1 : 1);
      } catch {
        /* another origin */
      }
    },
    reload() {
      const p = pages.get(tab);
      if (WEBVIEW) (el() as Webview | null)?.reload();
      else if (p) {
        pages.set(tab, { ...p, reload: p.reload + 1 });
        changed();
      }
    },
    /** Stops the page loading. */
    stop() {
      if (WEBVIEW) (el() as Webview | null)?.stop();
    },
    /** Finds `text` in the page: a fresh search from where it is, else the next or previous match; its count comes to onFound.
     * Electron's findNext is true for a fresh search, not for the next match. */
    find(text: string, o: { forward: boolean; fresh: boolean }) {
      if (WEBVIEW && text) (el() as Webview | null)?.findInPage(text, { forward: o.forward, findNext: o.fresh });
    },
    stopFind() {
      if (WEBVIEW) (el() as Webview | null)?.stopFindInPage('clearSelection');
    },
    /** Calls back with the active match and the count, as each find goes; the answer stops it. */
    onFound(cb: (active: number, count: number) => void): () => void {
      const w = el();
      const on = (e: Event) => {
        const r = (e as Event & { result: { activeMatchOrdinal: number; matches: number } }).result;
        cb(r.activeMatchOrdinal, r.matches);
      };
      w?.addEventListener('found-in-page', on);
      return () => w?.removeEventListener('found-in-page', on);
    },
    /** Where the page is now, which moves as the person clicks in it; null for an iframe or a webview not loaded yet. */
    at(): string | null {
      try {
        return WEBVIEW ? ((el() as Webview | null)?.getURL() ?? null) : null;
      } catch {
        return null;
      }
    },
    /** Loads `url` in a webview even when its src already names it (the page moved on since); false where it cannot. */
    load(url: string): boolean {
      const w = WEBVIEW ? (el() as Webview | null) : null;
      if (!w) return false;
      const p = pages.get(tab);
      if (p?.by && p.url !== url) {
        pages.set(tab, { ...p, url, by: undefined, now: undefined }); // the agent's address picked the session: this one picks its own
        changed();
        return true;
      }
      // A failed load shows as the page's own failure (WebFailed); a page not attached yet throws, and its src names the address.
      void (async () => w.loadURL(url))().catch(() => undefined);
      return true;
    },
    /** Null for an iframe, or a webview not loaded yet. */
    id(): number | null {
      try {
        return WEBVIEW ? ((el() as Webview | null)?.getWebContentsId() ?? null) : null;
      } catch {
        return null;
      }
    },
  };
}

/** The slot the tab's page is laid over: the newest on screen. */
const slotOf = (tab: string) =>
  slots
    .get(tab)
    ?.filter((b) => b.isConnected)
    .at(-1);

/** Where the tab's page shows: an empty box its page is laid over. */
export function WebSlot({ tab, url, on, children }: { tab: string; url: string; on: On | null | undefined; children?: ReactNode }) {
  const node = on?.node ?? '';
  const cluster = on?.cluster ?? '';
  const unknown = on === undefined;
  useEffect(() => {
    const p = pages.get(tab);
    const at = unknown ? p?.on : node ? { cluster, node } : null;
    if (p?.asked !== url || (p.on === undefined) !== (at === undefined) || p.on?.node !== at?.node || p.on?.cluster !== at?.cluster) {
      // A page not open yet (after a restart) goes back to where it was; a new address asked for goes there.
      const start = !p ? webTitles.start(tab, url) : p.asked !== url ? url : p.url;
      closedByPerson.delete(tab);
      const moved = !!p && p.asked !== url && p.url === url; // the page went there by itself: it stays on that machine
      const kept = p && (moved || p.asked === url) ? { by: p.by, now: p.now } : {};
      pages.set(tab, { tab, url: start, asked: url, reload: p?.reload ?? 0, on: at, ...kept });
      heldHere(tab);
      changed();
      if (moved) webPage(tab).load(url); // its src names the address already
    }
  }, [tab, url, cluster, node, unknown]);
  // A press in the page is not one in this pane's own elements: the shell tells it (webtab_pressed).
  const mine = useRef<HTMLDivElement>(null);
  const takeKeys = useContext(PaneTakes);
  const onPress = useEffectEvent(() => {
    if (slotOf(tab) === mine.current) takeKeys();
  });
  useEffect(() => pagePresses.on(tab, onPress), [tab]);
  const ref = (box: HTMLDivElement | null) => {
    mine.current = box;
    if (!box) return;
    slots.set(tab, [...(slots.get(tab) ?? []), box]);
    return () =>
      void slots.set(
        tab,
        (slots.get(tab) ?? []).filter((b) => b !== box),
      );
  };
  // What it holds shows only where its page is hidden (a load that failed).
  return (
    <div ref={ref} {...{ [WEB_SLOT]: '' }} className="min-h-0 flex-1 bg-bg">
      {children}
    </div>
  );
}

/** On the place a web tab's page is laid over: a page whose place is hidden is hidden too. */
export const WEB_SLOT = 'data-web-slot';

/** While a tab is dragged, the pages let it through to the drop places under them. */
let dragging = false;

/** Lays each page over the newest slot of its tab on screen, or hides it; one loop for every page, writing only what changed. */
const last = new Map<string, string>();
function place() {
  for (const [tab, el] of els) {
    const slot = slotOf(tab);
    const r = slot?.getBoundingClientRect();
    // A page whose load failed is hidden, so its slot shows why in place of the webview's blank page.
    const failed = !!webTitles.peek(tab)?.failed;
    const z = layerZ(slot);
    // Shown where its slot is drawn: not under a hidden ancestor, nor, over a layer, under Settings, which covers every layer.
    const covered = !slot?.checkVisibility({ visibilityProperty: true }) || (z > STYLE.zIndex && settingsOpen());
    const shown = !!r && r.width > 0 && r.height > 0 && !covered;
    const seen = shown && !failed;
    const s = webAgents.get();
    const driven = !!s.tabs[tab]?.agent || s.kept.some((k) => k.tab === tab);
    const size = webSizes.get(tab);
    // The marks are drawn outside their pane, so they take its quiet colours from here.
    const quiet = !!slot?.closest('.unfocused');
    const key = shown
      ? `${r.left},${r.top},${r.width},${r.height},${dragging},${size?.width},${size?.height},${failed},${z},${quiet}`
      : `off,${driven}`;
    if (last.get(tab) === key) continue;
    last.set(tab, key);
    // A page never laid over a slot has the webview's default box, too small to use: it gets the agent's size or UNLAID.
    const unlaid = !shown && driven && !el.style.width;
    const b = shown ? sized(r, size) : unlaid ? { left: 0, top: 0, ...(size ?? UNLAID) } : null;
    const box = b ? { left: `${b.left}px`, top: `${b.top}px`, width: `${b.width}px`, height: `${b.height}px` } : {};
    const edge = { outline: size && shown ? '1px solid var(--color-border)' : '' };
    const over = { zIndex: String(z) };
    Object.assign(el.style, {
      ...hiding({ shown: seen, driven }),
      pointerEvents: seen && !dragging ? 'auto' : 'none',
      ...box,
      ...edge,
      ...over,
    });
    if (shown && WEBVIEW) webSizes.pane(tab, r.width, r.height);
    else if (b && WEBVIEW) webSizes.pane(tab, b.width, b.height);
    const m = marks.get(tab);
    if (!m) continue;
    Object.assign(m.style, { display: seen ? 'block' : 'none', ...box, zIndex: String(z + 1) });
    m.classList.toggle('unfocused', quiet);
  }
}

/** The layer of every web tab's page, once at the app's root. */
export function WebPages() {
  const all = useSyncExternalStore(subscribe, snapshot);
  useEffect(() => {
    const on = () => (dragging = true);
    // A drag that ends outside the window may send no dragend: the next press or leaving the window ends it.
    const off = () => (dragging = false);
    const ons = [
      ['dragstart', on],
      ['dragend', off],
      ['drop', off],
      ['pointerdown', off],
      ['blur', off],
    ] as const;
    for (const [e, f] of ons) addEventListener(e, f, { capture: true });
    let frame = 0;
    const loop = () => {
      place();
      frame = requestAnimationFrame(loop);
    };
    loop();
    const off2 = serveAgents();
    const off3 = webAgents.subscribe(openAsked);
    // rAF stops while the window is not drawn: a tab an agent just took must stop hiding now, or its shot and input hang.
    const off4 = webAgents.subscribe(place);
    openAsked();
    return () => {
      cancelAnimationFrame(frame);
      off2?.();
      off3();
      off4();
      for (const [e, f] of ons) removeEventListener(e, f, { capture: true });
    };
  }, []);
  return (
    <>
      {all.map((p) => (
        <Laid key={p.tab} page={p} />
      ))}
    </>
  );
}

/** Tells the shell which page shows the tab, and the machine its localhost is on. */
function tellPage(tab: string) {
  const p = pages.get(tab);
  if (!p) return;
  try {
    const id = (els.get(tab) as Webview).getWebContentsId(); // throws before dom-ready, which tells again
    void shell()
      ?.webTab?.({ tab, id, open: opens.get(tab), here: takeGiven(tab), on: nowOn(p) })
      .catch(() => undefined); // background bookkeeping the person did not ask for: no toast
    opens.delete(tab);
  } catch {
    /* not ready yet: did-attach or dom-ready tells */
  }
}

/** Tells the shell which page shows the tab once it is attached, so agents can be given it, and that it is gone when it goes. */
function tellShell(tab: string) {
  const el = els.get(tab) as Webview | undefined;
  if (!el) return;
  const tell = () => tellPage(tab);
  const title = (e: Event) => webTitles.title(tab, (e as Event & { title: string }).title);
  const moved = (e: Event) => {
    const n = e as Event & { url: string; isMainFrame?: boolean };
    if (n.isMainFrame !== false) webTitles.at(tab, n.url, n.type === 'did-navigate');
  };
  const on = [
    ['did-attach', tell],
    ['dom-ready', tell], // its id is readable only after dom-ready, which may come after did-attach
    ['page-title-updated', title],
    ['did-navigate', moved],
    ['did-navigate-in-page', moved],
  ] as const;
  for (const [n, f] of on) el.addEventListener(n, f);
  tell();
  return () => {
    for (const [n, f] of on) el.removeEventListener(n, f);
    const closed = closedByPerson.delete(tab);
    void shell()?.webTab?.({ tab, id: null, ...(closed ? { closed } : {}) });
  };
}

function Laid({ page }: { page: Page }) {
  const { tab, url, reload, by } = page;
  const on = machineOf(page);
  const partition = usePartition(tab, on, by?.url ?? url);
  const ref = (el: HTMLElement | null) => {
    if (!el) return;
    els.set(tab, el);
    last.delete(tab);
    place(); // now, not on the next frame: a minimized window draws no frames, and a kept page needs its size to be used
    return () => void (els.get(tab) === el && els.delete(tab) && last.delete(tab));
  };
  // A page moved to another session is a new webview: its listeners go on it.
  useEffect(() => (WEBVIEW && partition ? tellShell(tab) : undefined), [tab, partition]);
  // A page that stays while its tab's machine changes is told again.
  const now = nowOn(page);
  const machine = now && `${now.cluster}/${now.node}`;
  useEffect(() => (WEBVIEW ? tellPage(tab) : undefined), [tab, machine]);
  useEffect(() => {
    const el = WEBVIEW && partition ? els.get(tab) : undefined;
    return el ? followLive(tab, el) : undefined;
  }, [tab, partition]);
  const markRef = (m: HTMLDivElement | null) => {
    if (!m) return;
    marks.set(tab, m);
    last.delete(tab);
    place(); // a layer that came after its page was placed takes the page's box now
    return () => void (marks.get(tab) === m && marks.delete(tab));
  };
  if (WEBVIEW && !partition) return null;
  return WEBVIEW ? (
    <>
      <webview key={partition} ref={ref} src={url} partition={partition!} {...POPUPS} style={STYLE} />
      <div ref={markRef} style={MARKS}>
        <WebDrive tab={tab} />
      </div>
    </>
  ) : (
    <iframe key={reload} ref={ref} src={url} title={url} style={STYLE} />
  );
}

/** Opens each tab an agent asked for as a page here, kept until its chat takes it; drops one its agent let go of meanwhile. */
let opening = false;
function openAsked() {
  if (opening) return; // its own keep and closed tell it again
  opening = true;
  const s = webAgents.get();
  for (const o of s.opening) {
    const tab = newId();
    const on = askedOn(o);
    pages.set(tab, { tab, url: BLANK, asked: o.url, reload: 0, on, by: { url: o.url, on } });
    heldHere(tab);
    opens.set(tab, o.open);
    webAgents.keep(o.open, tab);
  }
  for (const tab of keptClosing(s)) {
    pages.delete(tab);
    webAgents.closed(tab);
    webAgents.forget([tab]);
  }
  const ended = awayEnded(s);
  for (const tab of ended) {
    pages.delete(tab);
    webAgents.unaway(tab);
    webAgents.forget([tab]);
  }
  opening = false;
  if (s.opening.length || keptClosing(s).length || ended.length) changed();
}

/** An agent goes to an address (webtab_go): its tab's page is made anew where that loads in another session. */
function goElsewhere(n: Extract<ShellWebTabNotice, { kind: 'webtab_go' }>) {
  const p = pages.get(n.tab);
  if (!p) return;
  const on = askedOn(n);
  pages.set(n.tab, n.stays ? { ...p, now: on } : { ...p, url: BLANK, by: { url: n.url, on }, now: undefined });
  changed();
}

/** The page went by itself to a localhost address of its tab's machine (webtab_move): it is made anew there, on that address. */
function goOn(n: Extract<ShellWebTabNotice, { kind: 'webtab_move' }>) {
  const p = pages.get(n.tab);
  if (!p) return;
  pages.set(n.tab, { ...p, url: n.url, by: { url: n.url, on: n.on }, now: undefined });
  changed();
}

/** The person closes a background tab's page for good: its agent is told. */
export function closeAway(tab: string) {
  if (!webAgents.get().away.some((k) => k.tab === tab)) return;
  webAgents.unaway(tab);
  dropWebPages(new Set(webPageTabs().filter((t) => t !== tab)), { byPerson: true });
}

/** Takes the daemon's web tab notices and says the window serves web tabs; the shell's webview only. */
function serveAgents() {
  const sh = shell();
  if (!WEBVIEW || !sh?.onWebTabNotice || !sh.webTabsReady) return;
  const off = sh.onWebTabNotice((n) => {
    if (n.kind === 'webtab_go') goElsewhere(n);
    else if (n.kind === 'webtab_move') goOn(n);
    else if (n.kind === 'webtab_size') webSizes.agent(n.tab, n.size);
    else if (n.kind === 'webtab_download')
      toast(n.ok ? `Downloaded ${n.name}` : `Download failed: ${n.name}`, n.ok ? {} : { tone: 'warning' });
    else if (n.kind === 'webtab_resume_failed') toast(n.message || 'Could not give the page back', { tone: 'warning' });
    else if (n.kind === 'webtab_here_failed') hereFailed.add(n.tab, n.message);
    else if (n.kind === 'webtab_open_link') linkOpens.emit(n.tab, n.url);
    else if (n.kind === 'webtab_key') barKeys.emit(n.tab, n.act);
    else if (n.kind === 'webtab_pressed') pagePresses.emit(n.tab);
    else if (n.kind === 'window_focus') windowFocus(n);
    else webAgents.apply(n);
  });
  void sh.webTabsReady().catch(() => undefined); // background bookkeeping the person did not ask for: no toast
  return off;
}
