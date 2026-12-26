// Under the message box: what the agent is looking at (its browser, simulator, the window it captured), each a click away.
import { hostOf } from '@handline/app-core/shared';
import { useAgents, useRead, useReadScreenPicture, useScreen, useWrite } from '@handline/app-data';
import type { AgentScreen, ScreenSource } from '@handline/client';
import { AppWindow, ChevronDown, Globe, KeyRound, LoaderCircle, Monitor, Smartphone, X } from 'lucide-react';
import { useEffect, useState, type MouseEvent, type ReactNode } from 'react';
import { chip } from '#src/chat/agent/menuParts.tsx';
import { webOf } from '#src/layout/kinds.tsx';
import { useOpenable } from '#src/layout/openable.tsx';
import { useOpenTab } from '#src/layout/openTab.tsx';
import { revealWebTab } from '#src/layout/webTabsHere.tsx';
import { pickScreen } from '#src/tools/screenPick.ts';
import { useWebTabsHere } from '#src/tools/webHere.ts';
import { webAsked } from '#src/tools/webPages.tsx';
import { WORD } from '#src/tools/ScreenTab.tsx';
import { Popover } from '#src/ui/Popover.tsx';
import { actWord } from '#src/ui/AgentHold.tsx';
import { blobOf } from '#src/ui/blob.ts';
import { IconButton } from '#src/ui/IconButton.tsx';
import { toast } from '#src/ui/toast.tsx';
import { uuid } from '#src/ui/uuid.ts';
import { ImageViewer } from '#src/viewer/ImageViewer.tsx';
import { toastFailed } from '#src/ui/toastFailed.ts';

const ICON: Record<ScreenSource, typeof Globe> = { browser: Globe, sim: Smartphone, window: AppWindow };

/** A screen's own name: the page's title, the device, the window. */
export function screenName(s: AgentScreen) {
  if (s.source === 'browser') return s.title || hostOf(s.url) || WORD.browser;
  if (s.source === 'sim') return [s.device, s.app].filter(Boolean).join(' · ') || WORD.sim;
  return [s.app, s.title].filter(Boolean).join(' · ') || WORD.window;
}

export function ScreenJump({ agent }: { agent: string }) {
  const screens = useAgents().data?.agents.find((a) => a.key === agent)?.screens ?? [];
  const [open, setOpen] = useState(false);
  const [capture, setCapture] = useState<string | null>(null);
  const shown = capture && <LastCapture agent={agent} name={capture} onClose={() => setCapture(null)} />;
  if (!screens.length) return shown || null;
  if (screens.length === 1)
    return (
      <>
        <Opener agent={agent} screen={screens[0]} onCapture={setCapture} className={chip} />
        {shown}
      </>
    );
  return (
    <>
      <Popover
        side="top"
        open={open}
        onOpenChange={setOpen}
        trigger={
          <button type="button" className={`${chip} shrink-0`}>
            <Monitor size={13} className="shrink-0" />
            <span>
              {screens.length}
              <span className="sr-only @2xl:not-sr-only"> screens</span>
            </span>
            <ChevronDown size={13} className="shrink-0" />
          </button>
        }
      >
        <div className="-m-2 flex w-72 flex-col">
          {screens.map((s) => (
            <Opener
              key={s.source}
              agent={agent}
              screen={s}
              kind
              onCapture={setCapture}
              onOpened={() => setOpen(false)}
              className="flex h-8 min-w-0 flex-1 items-center gap-2 rounded-sm px-2 text-left outline-none hover:bg-hover focus-visible:bg-hover"
            />
          ))}
        </div>
      </Popover>
      {shown}
    </>
  );
}

/** One screen as a button: a click opens it here, Cmd-click in a new tab; a Web tab comes up where it is, a window shows its last capture. */
function Opener({
  agent,
  screen,
  kind = false,
  onCapture,
  onOpened,
  className,
}: {
  agent: string;
  screen: AgentScreen;
  kind?: boolean;
  onCapture: (name: string) => void;
  onOpened?: () => void;
  className: string;
}) {
  const Icon = ICON[screen.source];
  const tab = useOpenable('screen', { focus: () => pickScreen(agent, screen.source), onOpen: () => onOpened?.() });
  const showWeb = useShowWeb();
  const here = useWebTabsHere();
  // A page in the app on another Mac is watched in the agent's screen view, as a browser of its own is: a copy of it here is not its page.
  const webTab = screen.web_tab && here.has(screen.web_tab) ? screen.web_tab : null;
  const props =
    screen.source === 'window'
      ? {
          onClick: () => {
            onCapture(screenName(screen));
            onOpened?.();
          },
        }
      : webTab
        ? {
            onClick: (e: MouseEvent) => {
              e.preventDefault();
              showWeb(webTab, screen.url);
              onOpened?.();
            },
          }
        : tab;
  if (screen.in_use) return <LiveChip agent={agent} screen={screen} className={className} tab={tab} />;
  return (
    <span className="flex min-w-0 items-center gap-1">
      <button type="button" {...props} className={className} title={screen.url}>
        <Icon size={13} className="shrink-0" />
        {kind && <span className="shrink-0 font-medium text-fg">{WORD[screen.source]}</span>}
        <span className="max-w-56 truncate">{screenName(screen)}</span>
      </button>
      <CloseScreen agent={agent} source={screen.source} />
    </span>
  );
}

/** The screen the agent uses now, as its chip: a tiny live picture, the screen's name and what the agent is doing; yellow with the login it
 *  waits for. A click opens the screen as its own tab (or brings it up); Option-click opens it beside, and the chip drags like any tab. */
function LiveChip({
  agent,
  screen,
  className,
  tab,
}: {
  agent: string;
  screen: AgentScreen;
  className: string;
  tab: ReturnType<typeof useOpenable>;
}) {
  const { frame, action } = useScreen(agent, screen.source);
  const SourceIcon = ICON[screen.source];
  const login = screen.needs === 'login';
  return (
    <button type="button" {...tab} className={`${className} ${login ? 'text-warning-text' : ''}`}>
      {frame ? (
        <img
          alt=""
          draggable={false}
          src={`data:image/jpeg;base64,${frame.data}`}
          className="h-4 w-auto shrink-0 rounded-xs border border-border"
        />
      ) : (
        <SourceIcon size={13} className="shrink-0" />
      )}
      <span className="max-w-40 truncate">{screenName(screen)}</span>
      <span className={`flex items-center gap-1 ${login ? 'font-medium' : 'text-muted'}`}>
        {login && <KeyRound size={12} aria-hidden />}
        {login ? 'Needs you: log in' /* copy-ok: the owner-approved words */ : `· ${actWord(action?.kind)}`}
      </span>
    </button>
  );
}

/** Brings up the agent's Web tab `id`, one this app holds, in the background too: it keeps its id, so the agent's page goes on in it. */
export function useShowWeb() {
  // eslint-disable-next-line no-restricted-syntax -- a held page reopens under its own tab id, which useOpenable cannot pass
  const openTab = useOpenTab();
  return (id: string, url?: string) => {
    if (revealWebTab(id)) return;
    const asked = webAsked(id) ?? url;
    if (asked) openTab(webOf(asked), 'side', { id });
  };
}

/** Closes the screen: the agent's browser or device shuts, the window is forgotten. */
function CloseScreen({ agent, source }: { agent: string; source: ScreenSource }) {
  const close = useWrite('screen.close', agent);
  const run = () => close.mutate({ agent, source, request_id: uuid() });
  return (
    <IconButton size="sm" label={`Close ${WORD[source]}`} disabled={close.isPending} onClick={run}>
      {close.isPending ? <LoaderCircle size={12} className="animate-spin" /> : <X size={12} />}
    </IconButton>
  );
}

/** The newest picture the agent took with hl screen. */
function LastCapture({ agent, name, onClose }: { agent: string; name: string; onClose: () => void }) {
  const history = useRead('screen.history', { limit: 500 });
  const read = useReadScreenPicture();
  const [url, setUrl] = useState<string | null>(null);
  const id = history.data?.captures.find((c) => c.agent === agent && c.has_picture)?.id;
  useEffect(() => {
    if (history.isError) {
      toastFailed('Captures did not load', history.error);
      return onClose();
    }
    if (!history.isSuccess) return;
    if (!id) {
      toast(`No picture of ${name} yet`, { tone: 'warning' });
      return onClose();
    }
    let made: string | null = null;
    let gone = false;
    read(id)
      .then((b) => {
        if (gone) return;
        made = URL.createObjectURL(blobOf(b));
        setUrl(made);
      })
      .catch((e: unknown) => {
        if (gone) return;
        toastFailed('The picture did not open', e);
        onClose();
      });
    return () => {
      gone = true;
      if (made) URL.revokeObjectURL(made);
    };
  }, [history.isSuccess, history.isError, id]); // eslint-disable-line react-hooks/exhaustive-deps
  return url ? <ImageViewer pictures={[{ url, name }]} onClose={onClose} /> : (null as ReactNode);
}
