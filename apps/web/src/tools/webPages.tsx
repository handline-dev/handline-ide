// A web tab's page lives in the shell, not in its tab, so moving the tab does not reload it: the shell keeps it as an offscreen page
// (webPaint.ts) and paints it on the canvas of each slot that shows its tab (WebCanvas.tsx); it goes once no layout has the tab
// (sweepTabState). An agent's tab opens at once. In a plain browser a tab's page is an iframe in its slot.
import type { ShellWebTabNotice } from '@handline/app-core/shared';
import { listeners } from '#src/persist/store.ts';
import { useContext, useEffect, useEffectEvent, useRef, useSyncExternalStore, type ReactNode } from 'react';
import { shell } from '#src/shell.ts';
import { windowFocus } from '#src/theme.ts';
import { PaneTakes } from '#src/layout/openTab.tsx';
import { askedOn, awayEnded, keptClosing, webAgents } from '#src/tools/webAgents.ts';
import { newId } from '#src/layout/tree.ts';
import { heldHere, hereFailed, takeGiven } from '#src/tools/webHere.ts';
import { setRemote, usePartition, type On } from '#src/tools/webSession.ts';
import { useWebSize, webSizes } from '#src/tools/webSizes.ts';
import { useWebTitles, webTitles } from '#src/tools/webTitles.ts';
import { UNLAID } from '#src/tools/webBox.ts';
import { barKeys, linkOpens, pagePresses } from '#src/tools/webLinks.ts';
import { toast } from '#src/ui/toast.tsx';
import { downloaded } from '#src/tools/webDownload.tsx';
import { WebCanvas } from '#src/tools/WebCanvas.tsx';
import {
  closePaint,
  hasPaint,
  hearPaint,
  leavePaint,
  onPaintFound,
  openPaint,
  paintAct,
  paintId,
  painted,
  subscribePaint,
} from '#src/tools/webPaint.ts';
import { placeAll, unplace } from '#src/tools/webPlace.ts';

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

const pages = new Map<string, Page>();
/** The slots showing each tab, the newest last: a press in the page is one in the newest drawn. */
const slots = new Map<string, HTMLElement[]>();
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

/** Back, forward, reload, find and the id to capture the tab's page by. Back and forward reach an iframe's history on the app's origin
 * only. */
export function webPage(tab: string) {
  const iframe = () => document.querySelector<HTMLIFrameElement>(`iframe[data-web-page="${CSS.escape(tab)}"]`);
  return {
    go(go: 'back' | 'forward') {
      if (painted()) return paintAct(tab, { act: 'go', to: go });
      try {
        iframe()?.contentWindow?.history.go(go === 'back' ? -1 : 1);
      } catch {
        /* another origin */
      }
    },
    reload() {
      const p = pages.get(tab);
      if (painted()) paintAct(tab, { act: 'go', to: 'reload' });
      else if (p) {
        pages.set(tab, { ...p, reload: p.reload + 1 });
        changed();
      }
    },
    /** Stops the page loading. */
    stop() {
      paintAct(tab, { act: 'go', to: 'stop' });
    },
    /** Finds `text` in the page: a fresh search from where it is, else the next or previous match; its count comes to onFound. */
    find(text: string, o: { forward: boolean; fresh: boolean }) {
      if (text) paintAct(tab, { act: 'find', text, forward: o.forward, fresh: o.fresh });
    },
    stopFind() {
      paintAct(tab, { act: 'stopFind' });
    },
    /** Calls back with the active match and the count, as each find goes; the answer stops it. */
    onFound(cb: (active: number, count: number) => void): () => void {
      return onPaintFound(tab, cb);
    },
    /** Where the page is now, which moves as the person clicks in it; null for an iframe or a page not loaded yet. */
    at(): string | null {
      return painted() ? (webTitles.peek(tab)?.url ?? null) : null;
    },
    /** Loads `url` even when the tab already names it (the page moved on since); false where it cannot. */
    load(url: string): boolean {
      if (!painted() || !hasPaint(tab)) return false;
      const p = pages.get(tab);
      if (p?.by && p.url !== url) {
        pages.set(tab, { ...p, url, by: undefined, now: undefined }); // the agent's address picked the session: this one picks its own
        changed();
        return true;
      }
      paintAct(tab, { act: 'load', url }); // a failed load shows as the page's own failure (WebFailed)
      return true;
    },
    /** Null for an iframe, or a page the shell has not opened yet. */
    id(): number | null {
      return paintId(tab);
    },
  };
}

/** The slot the tab's page is laid over: the newest drawn, else the newest on screen. The IDE and the town show one tab each in a slot
 *  of its own (layout/carry.ts), and the IDE's stays mounted, not drawn, under the town. */
function slotOf(tab: string) {
  const on = slots.get(tab)?.filter((b) => b.isConnected) ?? [];
  return [...on].reverse().find((b) => b.checkVisibility({ visibilityProperty: true })) ?? on.at(-1);
}

/** Where the tab's page shows: its canvas, or its iframe in a plain browser. `children` show in its place where its load failed. */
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
  const size = useWebSize(tab);
  const failed = !!useWebTitles()[tab]?.failed;
  const page = useSyncExternalStore(subscribe, () => pages.get(tab));
  return (
    <div ref={ref} className="relative min-h-0 flex-1 bg-bg">
      {painted() ? (
        <WebCanvas tab={tab} size={size} hidden={failed} />
      ) : (
        page && (
          <iframe
            key={page.reload}
            data-web-page={tab}
            src={page.url}
            title={page.url}
            className="absolute inset-0 size-full border-0"
            style={{ background: 'white' }} // under the page, as a browser draws one that sets no background
          />
        )
      )}
      {children}
    </div>
  );
}

/** Every page the app keeps, each opened in the shell (Laid), placed where its tab shows it; once at the app's root. */
export function WebPages() {
  const all = useSyncExternalStore(subscribe, snapshot);
  useEffect(() => {
    let frame = 0;
    const loop = () => {
      placeAll(pages.keys());
      frame = requestAnimationFrame(loop);
    };
    loop();
    const place = () => placeAll(pages.keys());
    // rAF stops while the window is not drawn: a tab an agent just took must paint now, or its shot and input hang. A key goes to the
    // page the focus is in from the moment it moves.
    addEventListener('focusin', place);
    addEventListener('focusout', place);
    const off1 = hearPaint();
    const off2 = serveAgents();
    const off3 = webAgents.subscribe(openAsked);
    const off4 = webAgents.subscribe(place);
    const off5 = subscribePaint(place);
    openAsked();
    return () => {
      cancelAnimationFrame(frame);
      removeEventListener('focusin', place);
      removeEventListener('focusout', place);
      off1();
      off2?.();
      off3();
      off4();
      off5();
    };
  }, []);
  if (!painted()) return null;
  return (
    <>
      {all.map((p) => (
        <Laid key={p.tab} page={p} />
      ))}
    </>
  );
}

/** Tells the shell which page shows the tab, and the machine its localhost is on. */
function tellPage(tab: string, id: number) {
  const p = pages.get(tab);
  if (!p) return;
  void shell()
    ?.webTab?.({ tab, id, open: opens.get(tab), here: takeGiven(tab), on: nowOn(p) })
    .catch(() => undefined); // background bookkeeping the person did not ask for: no toast
  opens.delete(tab);
}

/** The tab's page in the shell: opened in its machine's session (made anew when that changes, or when it crashed), told to the shell
 * so agents can be given it, and closed when the tab goes. */
function Laid({ page }: { page: Page }) {
  const { tab, url, by } = page;
  const on = machineOf(page);
  const partition = usePartition(tab, on, by?.url ?? url);
  const open = useSyncExternalStore(subscribePaint, () => hasPaint(tab));
  const id = useSyncExternalStore(subscribePaint, () => paintId(tab));
  const opening = useEffectEvent((partition: string) => {
    unplace(tab);
    // Sized to its slot once one shows it; an agent's tab not shown anywhere yet is laid out at the agent's size.
    openPaint(tab, { url: pages.get(tab)?.url ?? url, partition, ...(webSizes.get(tab) ?? UNLAID) });
  });
  useEffect(() => {
    if (partition) opening(partition);
    else leavePaint(tab, url);
  }, [tab, partition, open, url]);
  const now = nowOn(page);
  const machine = now && `${now.cluster}/${now.node}`;
  useEffect(() => {
    if (id === null) return;
    tellPage(tab, id);
    return () => {
      const closed = !pages.has(tab) && closedByPerson.delete(tab);
      void shell()?.webTab?.({ tab, id: null, ...(closed ? { closed } : {}) });
    };
  }, [tab, id]);
  // A page that stays while its tab's machine changes is told again.
  useEffect(() => {
    if (id !== null) tellPage(tab, id);
    // eslint-disable-next-line react-hooks/exhaustive-deps -- told on a machine change; the id's own effect tells a new page
  }, [machine]);
  // After the shell is told the tab is gone, which says whether the person closed it.
  useEffect(() => () => closePaint(tab), [tab]);
  return null;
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

/** Takes the daemon's web tab notices and says the window serves web tabs; in the shell only. */
function serveAgents() {
  const sh = shell();
  if (!painted() || !sh?.onWebTabNotice || !sh.webTabsReady) return;
  const off = sh.onWebTabNotice((n) => {
    if (n.kind === 'webtab_go') goElsewhere(n);
    else if (n.kind === 'webtab_move') goOn(n);
    else if (n.kind === 'webtab_size') webSizes.agent(n.tab, n.size);
    else if (n.kind === 'webtab_download') downloaded(n);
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
