// A web tab's page is drawn in the newest slot on screen that shows its tab and moves between slots live, without a reload
// (tools/webSurface.ts); it is kept out of view while no slot shows it, and goes once no layout has the tab (sweepTabState) and its last
// slot is gone. An agent's tab opens at once.
import type { ShellWebTabNotice } from '@handline/app-core/shared';
import { listeners } from '#src/persist/store.ts';
import { useContext, useEffect, useEffectEvent, useLayoutEffect, useRef, useState, useSyncExternalStore, type ReactElement } from 'react';
import { createPortal } from 'react-dom';
import { shell } from '#src/shell.ts';
import { PaneTakes } from '#src/layout/openTab.tsx';
import { WebDrive } from '#src/tools/WebDrive.tsx';
import { askedOn, awayEnded, keptClosing, webAgents } from '#src/tools/webAgents.ts';
import { newId } from '#src/layout/tree.ts';
import { dragsThrough, onDragsThrough } from '#src/ui/dragThrough.ts';
import { heldHere, takeGiven } from '#src/tools/webHere.ts';
import { setRemote, usePartition, type On } from '#src/tools/webSession.ts';
import { webSizes } from '#src/tools/webSizes.ts';
import { webTitles } from '#src/tools/webTitles.ts';
import { followLive } from '#src/tools/webLive.ts';
import { pagePresses } from '#src/tools/webLinks.ts';
import { serveAgents } from '#src/tools/webNotices.ts';
import { carrySurface, IFRAME_STYLE, keepIn, KEEPER, MARKS, surfaces, WEBVIEW_STYLE } from '#src/tools/webSurface.ts';
import { webLeaving } from '#src/tools/webLeaving.ts';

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
  for (const t of tabs) if (webLeaving.back(t)) closedByPerson.delete(t);
  const now: string[] = [];
  for (const t of gone) {
    if (byPerson) closedByPerson.add(t);
    if (slotOf(t)) webLeaving.add(t);
    else now.push(t);
    setRemote(t, { remote: false });
  }
  if (gone.length) changed();
  forgetPages(now);
}

/** The pages go, and what was known of them: one leaving with its window goes when its last slot does. */
function forgetPages(tabs: string[]) {
  if (!tabs.length) return;
  for (const t of tabs) pages.delete(t);
  changed();
  webAgents.forget(tabs);
  webTitles.forget(tabs);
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

/** The slot the tab's page is laid over: the newest drawn, else the newest on screen. The IDE and the town show one tab each in a slot
 *  of its own (layout/carry.ts), and the IDE's stays mounted, not drawn, under the town. */
function slotOf(tab: string) {
  const on = slots.get(tab)?.filter((b) => b.isConnected) ?? [];
  return [...on].reverse().find((b) => b.checkVisibility({ visibilityProperty: true })) ?? on.at(-1);
}

/** Where the tab's page shows: an empty box its page is laid over. */
export function WebSlot({
  tab,
  url,
  on,
  children,
}: {
  tab: string;
  url: string;
  on: On | null | undefined;
  children?: ReactElement | false | null;
}) {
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
    if (webLeaving.back(tab)) closedByPerson.delete(tab);
    slots.set(tab, [...(slots.get(tab) ?? []), box]);
    place(); // now, not on the next frame: the page leaves the slot it was in as this one comes
    return () => {
      surfaces.leave(tab, box);
      slots.set(
        tab,
        (slots.get(tab) ?? []).filter((b) => b !== box),
      );
    };
  };
  // What it holds shows only where its page is hidden (a load that failed). Never text: React sets a slot's text by wiping it, page and
  // all. Nor may an ancestor of the slot be moved, which takes the page out of the document.
  return (
    <div ref={ref} {...{ [WEB_SLOT]: '' }} className="relative min-h-0 flex-1 bg-bg">
      {children}
    </div>
  );
}

/** On the place a web tab's page is laid over: a page whose place is hidden is hidden too. */
export const WEB_SLOT = 'data-web-slot';

/** Draws each page in the newest slot of its tab on screen, or keeps it out of view; one loop for every page, writing only what changed. */
const last = new Map<string, string>();
function place() {
  forgetPages(webLeaving.done((tab) => !!slotOf(tab)));
  for (const [tab, frame] of surfaces.entries()) {
    const slot = slotOf(tab);
    const r = slot?.getBoundingClientRect();
    const drawn = !!slot?.checkVisibility({ visibilityProperty: true });
    const at = drawn && slot && r?.width && r.height ? { slot, r } : null;
    const failed = !!webTitles.peek(tab)?.failed;
    const s = webAgents.get();
    const driven = !!s.tabs[tab]?.agent || s.kept.some((k) => k.tab === tab);
    const size = webSizes.get(tab);
    const where = at ? `${at.r.width},${at.r.height}` : 'off';
    const key = `${where},${driven},${dragsThrough()},${size?.width},${size?.height},${failed}`;
    if (last.get(tab) === key && surfaces.at(frame) === (at ? at.slot : surfaces.keeper())) continue;
    last.set(tab, key);
    if (at) {
      surfaces.show(tab, at, { size, failed, driven, through: dragsThrough() });
      if (WEBVIEW) webSizes.pane(tab, at.r.width, at.r.height);
      continue;
    }
    const unlaid = driven && !surfaces.drawn(tab);
    const box = surfaces.park(tab, { size, driven });
    if (unlaid && WEBVIEW) webSizes.pane(tab, box.width, box.height);
  }
}

/** The layer of every web tab's page, once at the app's root: it keeps each page while no slot shows it. */
export function WebPages() {
  const all = useSyncExternalStore(subscribe, snapshot);
  useEffect(() => {
    const off1 = onDragsThrough(place);
    let frame = 0;
    const loop = () => {
      frame = requestAnimationFrame(loop);
      place();
    };
    loop();
    const off2 = WEBVIEW ? serveAgents({ go: goElsewhere, move: goOn }) : undefined;
    const off3 = webAgents.subscribe(openAsked);
    // rAF stops while the window is not drawn: a tab an agent just took must stop hiding now, or its shot and input hang.
    const off4 = webAgents.subscribe(place);
    openAsked();
    return () => {
      cancelAnimationFrame(frame);
      off2?.();
      off3();
      off4();
      off1();
    };
  }, []);
  return (
    <div ref={keepIn} style={KEEPER}>
      {all.map((p) => (
        <Laid key={p.tab} page={p} />
      ))}
    </div>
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
  const [frame] = useState(surfaces.frame);
  const ready = !WEBVIEW || !!partition;
  useLayoutEffect(() => {
    if (!ready) return;
    surfaces.add(tab, frame);
    last.delete(tab);
    place();
    return () => {
      surfaces.remove(tab, frame);
      last.delete(tab);
    };
  }, [tab, frame, ready]);
  const ref = (el: HTMLElement | null) => {
    if (!el) return;
    els.set(tab, el);
    const off = WEBVIEW ? carrySurface(el, frame) : undefined;
    last.delete(tab);
    place(); // now, not on the next frame: a minimized window draws no frames, and a kept page needs its size to be used
    return () => {
      off?.();
      if (els.get(tab) === el && els.delete(tab)) last.delete(tab);
    };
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
  if (WEBVIEW && !partition) return null;
  const marks = (
    <div style={MARKS}>
      <WebDrive tab={tab} />
    </div>
  );
  return WEBVIEW ? (
    <>
      <webview key={partition} ref={ref} src={url} partition={partition!} {...POPUPS} style={WEBVIEW_STYLE} />
      {createPortal(marks, frame)}
    </>
  ) : (
    createPortal(
      <>
        <iframe key={reload} ref={ref} src={url} title={url} style={IFRAME_STYLE} />
        {marks}
      </>,
      frame,
    )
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
  dropWebPages(new Set(webPageTabs().filter((t) => t !== tab && !webLeaving.has(t))), { byPerson: true });
}
