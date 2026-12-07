import { ArrowLeft, ArrowRight, Camera, ExternalLink, Laptop, RotateCw, SquareDashedMousePointer, X } from 'lucide-react';
import { LAST_CHAT, toChat } from '#src/chat/toChat.ts';
import { chatOf, webOf } from '#src/layout/kinds.tsx';
import { useOpenTab } from '#src/layout/openTab.tsx';
import { ImageViewer, type MarkedPicture } from '#src/viewer/ImageViewer.tsx';
import { useEffect, useEffectEvent, useRef, useState, useSyncExternalStore, type KeyboardEvent, type SubmitEvent } from 'react';
import { read, usePersisted } from '#src/persist/kv.ts';
import { toast } from '#src/ui/toast.tsx';
import { useNameOf } from '@handline/app-data';
import { shell } from '#src/shell.ts';
import { usePageShot } from '#src/tools/pageShot.ts';
import { ServerPicker } from '#src/tools/ServerPicker.tsx';
import { WebSlot, webPage, useWebRemote } from '#src/tools/webPages.tsx';
import { useMachine } from '#src/tools/webMachine.ts';
import { webAgents } from '#src/tools/webAgents.ts';
import { IconButton } from '#src/ui/IconButton.tsx';
import { Input } from '#src/ui/Field.tsx';
import { WebMore } from '#src/tools/WebMore.tsx';
import { useWebSize, webSizes } from '#src/tools/webSizes.ts';
import { useWebTitles } from '#src/tools/webTitles.ts';
import { addressOf } from '#src/tools/webAddress.ts';
import { WebFailed } from '#src/tools/WebFailed.tsx';
import { WebFind } from '#src/tools/WebFind.tsx';
import { barKeys, linkOpens } from '#src/tools/webLinks.ts';
import { primaryMod } from '#src/ui/keys.ts';

/** The bar's keys, by letter or, where the key types no Latin letter (Cyrillic, say), by its place. */
const barKey = (e: KeyboardEvent) => {
  const k = e.key.toLowerCase();
  const place = /^[a-z]$/.test(k) ? '' : e.code;
  return k === 'f' || place === 'KeyF' ? 'find' : k === 'l' || place === 'KeyL' ? 'address' : null;
};

/** A web page beside the chat, its address kept per tab: a <webview> in the shell (every site shows), an iframe in a browser. */
export function WebTab({ tab, agent: shown, start = '' }: { tab: string; agent: string | null; start?: string }) {
  // A Web tab names no agent: it sends to the one the focused tab shows, else the one it had last, else the last chat opened.
  const [last, setLast] = useState(shown);
  if (shown && shown !== last) setLast(shown);
  const agent = shown ?? last ?? read<string | null>(LAST_CHAT, null);
  const nameOf = useNameOf();
  const to = agent ? nameOf(agent) : 'an agent';
  const needAgent = (go: () => void) => () => (agent ? go() : toast('Open an agent first', { tone: 'warning' }));
  const [url, setUrl] = usePersisted(`tab/${tab}/url`, start);
  // The agent the tab was opened from (a link in its chat, its server picked here, its own open): its localhost is on its machine.
  const [from, setFrom] = usePersisted<string | null>(`tab/${tab}/from`, null);
  const owner = useSyncExternalStore(webAgents.subscribe, () => webAgents.get().owners[tab] ?? null);
  const opener = from ?? owner ?? (start && shown ? shown : null);
  useEffect(() => {
    if (opener !== from) setFrom(opener);
  }, [opener, from, setFrom]);
  const machine = useMachine(opener);
  const remote = useWebRemote(tab);
  // The address bar follows the page where it moves (a click in it, an agent's open), as a browser's does.
  const live = useWebTitles()[tab];
  const at = live?.url;
  const failed = live?.failed;
  const [typed, setTyped] = useState(at ?? url);
  const [seen, setSeen] = useState(at);
  if (at !== seen) {
    setSeen(at);
    if (at) setTyped(at);
  }
  const size = useWebSize(tab);
  const page = webPage(tab);
  const canShoot = !!shell()?.capturePreview;
  // A webview says where its history goes and finds in its page; an iframe's are out of reach, so its buttons stay on.
  const webview = !!shell()?.webview;
  // 0 while the find bar is shut; each ask for it counts up, which brings the focus back to it.
  const [finding, setFinding] = useState(0);
  const addressRef = useRef<HTMLInputElement>(null);
  const toAddress = () => {
    addressRef.current?.focus();
    addressRef.current?.select();
  };
  const bar = (k: 'find' | 'address') => {
    if (k === 'address') toAddress();
    else if (url && webview) setFinding((n) => n + 1);
  };
  const onBarKey = useEffectEvent(bar);
  const canPick = !!shell()?.pickElement;
  // eslint-disable-next-line no-restricted-syntax -- sending a marked picture brings the chat up; no link is clicked
  const openTab = useOpenTab();
  // The page as it is on screen, or one element picked in it, to mark up and send to the agent's chat (the shell's webview only).
  const { shot, picking, capture, pick, close: closeShot } = usePageShot(page);
  // The page may have moved on from `url` (a click in it): the same address typed again loads it, not the page it moved to.
  const open = (a: string) => {
    if (a === page.at()) page.reload();
    else if (a === url && !page.load(a)) page.reload();
    setUrl(a);
    setTyped(a);
  };
  const pickServer = (u: string) => {
    setFrom(agent);
    open(u);
  };
  const nav = (go: 'back' | 'forward' | 'reload') => (go === 'reload' ? page.reload() : page.go(go));
  // Open Link in New Tab, picked in the page's menu, which the shell hands on.
  useEffect(() => linkOpens.on(tab, (u) => openTab(webOf(u), 'here')), [tab, openTab]);
  // Cmd-F and Cmd-L the page left alone, which the shell hands on.
  useEffect(() => barKeys.on(tab, onBarKey), [tab]);
  // Cmd-F and Cmd-L while the focus is in the tab's bar.
  const keys = (e: KeyboardEvent) => {
    // Not a key from the picture viewer, which React hands up through its portal.
    if (!primaryMod(e) || e.altKey || e.shiftKey || !e.currentTarget.contains(e.target as Node)) return;
    const k = barKey(e);
    if (!k) return;
    bar(k);
    e.preventDefault();
    e.stopPropagation();
  };
  const openAddress = (e: SubmitEvent<HTMLFormElement>) => {
    e.preventDefault();
    const a = addressOf(typed);
    if (a) open(a);
  };
  const openDevTools = () => {
    const id = page.id();
    if (id !== null) void shell()?.webTabDevTools?.(id);
  };
  const sendMarked = (marked: MarkedPicture[], send: boolean) => {
    if (!shot || !agent) return;
    // The chat is brought up first, so a chat it mounts is the one that takes the picture.
    openTab(chatOf(agent), 'here');
    if (!shown) toast(`Sent to ${nameOf(agent)}`);
    // A picked element's details ride on its picture.
    const out = shot.note ? marked.map((m) => ({ ...m, note: shot.note })) : marked;
    setTimeout(() => toChat(agent, out, send));
  };
  return (
    <div className="flex min-h-0 min-w-0 flex-1 flex-col" onKeyDown={keys}>
      <form className="relative flex h-9 shrink-0 items-center gap-1 border-b border-border px-2" onSubmit={openAddress}>
        <IconButton label="Back" onClick={() => nav('back')} disabled={webview ? !live?.back : !url}>
          <ArrowLeft size={14} />
        </IconButton>
        <IconButton label="Forward" onClick={() => nav('forward')} disabled={webview ? !live?.forward : !url}>
          <ArrowRight size={14} />
        </IconButton>
        {live?.loading ? (
          <IconButton label="Stop" onClick={() => page.stop()}>
            <X size={14} />
          </IconButton>
        ) : (
          <IconButton label="Reload" onClick={() => nav('reload')} disabled={!url}>
            <RotateCw size={14} />
          </IconButton>
        )}
        {agent && <ServerPicker agent={agent} current={url} onPick={pickServer} />}
        <Input
          ref={addressRef}
          autoFocus={!url}
          className="h-7 flex-1"
          placeholder="localhost:5173 or an address"
          value={typed}
          onChange={(e) => setTyped(e.target.value)}
          onFocus={(e) => e.target.select()}
        />
        {remote && machine && (
          <span className="flex shrink-0 items-center gap-1 text-xs text-muted" title={`Served from ${machine.name}`}>
            <Laptop size={12} aria-hidden />
            {machine.clusterName ? `${machine.name} · ${machine.clusterName}` : machine.name}
          </span>
        )}
        {url && canShoot && (
          <IconButton label={`Screenshot to send to ${to}`} onClick={needAgent(() => void capture())}>
            <Camera size={14} />
          </IconButton>
        )}
        {url && canPick && (
          <IconButton
            label={picking ? 'Click an element in the page, or stop picking (Esc)' : `Pick an element to send to ${to}`}
            aria-pressed={picking}
            className="aria-pressed:bg-selected aria-pressed:text-accent"
            onClick={needAgent(() => void pick())}
          >
            <SquareDashedMousePointer size={14} />
          </IconButton>
        )}
        {url && shell()?.webTabSize && <WebMore size={size} onSize={(s) => webSizes.set(tab, s)} onDevTools={openDevTools} />}
        {url && remote && (
          <IconButton label={`Served from ${machine?.name ?? 'another machine'}: opens only here`} disabled>
            <ExternalLink size={14} />
          </IconButton>
        )}
        {url && !remote && (
          <a
            href={url}
            target="_blank"
            rel="noreferrer"
            aria-label="Open in external browser"
            title="Open in external browser"
            className="grid size-7 place-items-center rounded-md text-muted hover:bg-hover/30"
          >
            <ExternalLink size={14} />
          </a>
        )}
        {live?.loading && (
          <div aria-hidden className="pointer-events-none absolute inset-x-0 -bottom-px h-0.5 overflow-hidden">
            <div className="page-loading h-full w-1/4 bg-accent" />
          </div>
        )}
      </form>
      {finding > 0 && url && <WebFind tab={tab} asked={finding} onClose={() => setFinding(0)} />}
      {url ? (
        <WebSlot tab={tab} url={url} on={machine && { cluster: machine.cluster, node: machine.node }}>
          {failed && <WebFailed failed={failed} machine={remote ? machine : null} loading={!!live?.loading} onLoad={(u) => page.load(u)} />}
        </WebSlot>
      ) : (
        <p className="m-auto text-sm text-muted">Type an address to open a page.</p>
      )}
      {shot && agent && (
        <ImageViewer
          pictures={[{ url: shot.url, name: 'page.png' }]}
          seed={shot.seed && [shot.seed]}
          onClose={closeShot}
          doneLabel="Send to chat"
          sendBare
          pen
          canSend
          onMarked={sendMarked}
        />
      )}
    </div>
  );
}
