import { Camera, ExternalLink, SquareDashedMousePointer } from 'lucide-react';
import { opensIn, useCluster } from '#src/connection/clusters.tsx';
import { LAST_CHAT, toChat } from '#src/chat/toChat.ts';
import { chatOf, webOf } from '#src/layout/kinds.tsx';
import { useOpenTab } from '#src/layout/openTab.tsx';
import { ImageViewer, type MarkedPicture } from '#src/viewer/ImageViewer.tsx';
import { useEffect, useEffectEvent, useRef, useState, useSyncExternalStore, type KeyboardEvent } from 'react';
import { read, usePersisted } from '#src/persist/kv.ts';
import { toast } from '#src/ui/toast.tsx';
import { useNameOf } from '@handline/app-data';
import { shell } from '#src/shell.ts';
import { usePageShot } from '#src/tools/pageShot.ts';
import { BarNames, machineWord } from '#src/tools/BarNames.tsx';
import { ServerPicker } from '#src/tools/ServerPicker.tsx';
import { WebSlot, webPage } from '#src/tools/webPages.tsx';
import { useWebRemote } from '#src/tools/webSession.ts';
import { useMachine, useRecordedMachine } from '#src/tools/webMachine.ts';
import { webAgents } from '#src/tools/webAgents.ts';
import { IconButton } from '#src/ui/IconButton.tsx';
import { BrowserBar, type BarGo } from '#src/tools/BrowserBar.tsx';
import { WebMore } from '#src/tools/WebMore.tsx';
import { useWebSize, webSizes } from '#src/tools/webSizes.ts';
import { useWebTitles } from '#src/tools/webTitles.ts';
import { WebFailed } from '#src/tools/WebFailed.tsx';
import { WebFind } from '#src/tools/WebFind.tsx';
import { barKeys, linkOpens } from '#src/tools/webLinks.ts';
import { primaryMod } from '#src/ui/keys.ts';
import { runningForUrl, type RecordedServer } from '#src/layout/webFrom.ts';

/** The bar's keys, by letter or, where the key types no Latin letter (Cyrillic, say), by its place. */
const barKey = (e: KeyboardEvent) => {
  const k = e.key.toLowerCase();
  const place = /^[a-z]$/.test(k) ? '' : e.code;
  return k === 'f' || place === 'KeyF' ? 'find' : k === 'l' || place === 'KeyL' ? 'address' : null;
};

type Props = {
  tab: string;
  agent: string | null;
  start?: string;
  /** The agent it was opened from, null for none; undefined when the one that opened it did not say. */
  opened?: string | null;
  running?: RecordedServer;
  onClearRunning?: () => void;
};

/** A web page beside the chat, its address kept per tab: the shell's page in the desktop app (every site shows), an iframe in a browser. */
export function WebTab({ tab, agent: shown, start = '', opened, running, onClearRunning }: Props) {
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
  const opener = from ?? owner ?? (opened === undefined && start && shown ? shown : (opened ?? null));
  useEffect(() => {
    if (opener !== from) setFrom(opener);
  }, [opener, from, setFrom]);
  const agentMachine = useMachine(opener);
  const cluster = useCluster();
  const recorded = useRecordedMachine(running?.node);
  const machine = running ? (recorded ?? null) : agentMachine;
  const on = running
    ? { cluster, node: running.node, running }
    : machine
      ? { cluster: machine.cluster, node: machine.node }
      : opener
        ? undefined
        : null;
  const otherSession = useWebRemote(tab);
  // A recorded server loads in a session of its own even on this Mac, so its machine says whether it is another's.
  const remote = running ? !!recorded : otherSession;
  // This Mac's own browser reaches a recorded server only by localhost.
  const browsable = !running || (recorded === null && ['127.0.0.1', '::1', '0.0.0.0', '::'].includes(running.address));
  // The address bar follows the page where it moves (a click in it, an agent's open), as a browser's does.
  const live = useWebTitles()[tab];
  const at = live?.url;
  const failed = live?.failed;
  const size = useWebSize(tab);
  const page = webPage(tab);
  const canShoot = !!shell()?.capturePreview;
  // The shell's page says where its history goes and finds in it; an iframe's are out of reach, so its buttons stay on.
  const shellPage = !!shell()?.webPaint;
  // 0 while the find bar is shut; each ask for it counts up, which brings the focus back to it.
  const [finding, setFinding] = useState(0);
  const addressRef = useRef<HTMLInputElement>(null);
  const toAddress = () => {
    addressRef.current?.focus();
    addressRef.current?.select();
  };
  const bar = (k: 'find' | 'address') => {
    if (k === 'address') toAddress();
    else if (url && shellPage) setFinding((n) => n + 1);
  };
  const onBarKey = useEffectEvent(bar);
  const canPick = !!shell()?.pickElement;
  // eslint-disable-next-line no-restricted-syntax -- sending a marked picture brings the chat up; no link is clicked
  const openTab = useOpenTab();
  // The page as it is on screen, or one element picked in it, to mark up and send to the agent's chat (the shell's page only).
  const { shot, picking, capture, pick, close: closeShot } = usePageShot(page);
  // The page may have moved on from `url` (a click in it): the same address typed again loads it, not the page it moved to.
  const open = (a: string) => {
    if (running && !runningForUrl(running, a)) {
      if (!onClearRunning) return;
      onClearRunning();
      setUrl(a);
      return;
    }
    if (a !== url) setUrl(a);
    else if (a === page.at() || !page.load(a)) page.reload();
  };
  const pickServer = (u: string) => {
    setFrom(agent);
    if (running) {
      if (!onClearRunning) return;
      onClearRunning();
      setUrl(u);
      return;
    }
    open(u);
  };
  const nav = (go: BarGo) => (go === 'reload' ? page.reload() : go === 'stop' ? page.stop() : page.go(go));
  // A new-tab link pressed in the page, or Open Link in New Tab in its menu, which the shell hands on: its localhost is this page's.
  const openLink = useEffectEvent((u: string) => {
    const opens = webOf(u);
    openTab(opensIn(cluster, opens), 'here', { from: opener, running: runningForUrl(running, u) });
  });
  useEffect(() => linkOpens.on(tab, openLink), [tab]);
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
  const openDevTools = () => {
    const id = page.id();
    if (id !== null) void shell()?.webTabDevTools?.(id);
  };
  const sendMarked = (marked: MarkedPicture[], picked?: string) => {
    const to = picked ?? agent;
    if (!shot || !to) return;
    // The chat is brought up first, so a chat it mounts is the one that takes the picture.
    openTab(chatOf(to), 'here');
    if (!shown || to !== shown) toast(`Sent to ${nameOf(to)}`);
    // A picked element's details ride on its picture.
    const out = shot.note ? marked.map((m) => ({ ...m, note: shot.note })) : marked;
    setTimeout(() => toChat(to, out));
  };
  return (
    <div className="flex min-h-0 min-w-0 flex-1 flex-col" onKeyDown={keys}>
      <BrowserBar
        at={at ?? url}
        asked={url}
        canBack={shellPage ? !!live?.back : !!url}
        canForward={shellPage ? !!live?.forward : !!url}
        canReload={!!url}
        loading={!!live?.loading}
        onGo={nav}
        onOpen={open}
        addressRef={addressRef}
        autoFocus={!url}
        before={agent && <ServerPicker agent={agent} current={url} onPick={pickServer} />}
      >
        {url && canShoot && (
          <IconButton label={`Screenshot to send to ${to}`} className="max-@lg:hidden" onClick={needAgent(() => void capture())}>
            <Camera size={14} />
          </IconButton>
        )}
        {url && canPick && (
          <IconButton
            label={picking ? 'Stop picking' : `Pick an element for ${to}`}
            aria-pressed={picking}
            className="aria-pressed:bg-selected aria-pressed:text-accent max-@lg:hidden"
            onClick={needAgent(() => void pick())}
          >
            <SquareDashedMousePointer size={14} />
          </IconButton>
        )}
        {url && shell()?.webTabSize && (
          <WebMore
            size={size}
            onSize={(s) => webSizes.set(tab, s)}
            onDevTools={openDevTools}
            narrow={{
              onShot: canShoot ? needAgent(() => void capture()) : undefined,
              onPick: canPick ? needAgent(() => void pick()) : undefined,
              external: remote || !browsable ? undefined : url,
            }}
          />
        )}
        {url && remote && (
          <IconButton label={`Served from ${machine?.name ?? 'another device'} · opens only here`} disabled>
            <ExternalLink size={14} />
          </IconButton>
        )}
        {url && !remote && browsable && (
          <a
            href={url}
            target="_blank"
            rel="noreferrer"
            aria-label="Open in external browser"
            title="Open in external browser"
            className="grid size-7 place-items-center rounded-md text-muted hover:bg-hover/30 max-@lg:hidden"
          >
            <ExternalLink size={14} />
          </a>
        )}
        {remote && machine && <BarNames names={[machineWord(machine)]} icon="device" from="xl" />}
      </BrowserBar>
      {finding > 0 && url && <WebFind tab={tab} asked={finding} onClose={() => setFinding(0)} />}
      {url ? (
        <WebSlot tab={tab} url={url} on={on}>
          {failed && (
            <WebFailed
              failed={failed}
              machine={remote ? machine : null}
              running={running}
              loading={!!live?.loading}
              onLoad={(u) => page.load(u)}
            />
          )}
        </WebSlot>
      ) : (
        <p className="m-auto text-sm text-muted">Type an address</p>
      )}
      {shot && agent && (
        <ImageViewer
          pictures={[{ url: shot.url, name: 'page.png' }]}
          seed={shot.seed && [shot.seed]}
          onClose={closeShot}
          doneLabel="Send to chat"
          sendTo={agent}
          sendBare
          pen
          onMarked={sendMarked}
        />
      )}
    </div>
  );
}
