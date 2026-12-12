// An agent's screen (its browser, its simulator), live beside its chat: watch what it clicks and types; a press in it takes it over.
import { useAgents, useNameOf, useScreen, useScreenPress, useWrite, why } from '@handline/app-data';
import { useStore } from '@handline/app-react';
import { SAME_NETWORK_ONLY, type ScreenInput, type ScreenSource } from '@handline/client';
import { Hand, Monitor, MonitorDown, MousePointerClick, X } from 'lucide-react';
import { useEffect, useSyncExternalStore } from 'react';
import { toast } from '#src/ui/toast.tsx';
import { BrowserBar } from '#src/tools/BrowserBar.tsx';
import { BarNames, machineWord } from '#src/tools/BarNames.tsx';
import { usePickedScreen } from '#src/tools/screenPick.ts';
import { hasWebTab, webAgents } from '#src/tools/webAgents.ts';
import { useWebTabsHere } from '#src/tools/webHere.ts';
import { useMachine } from '#src/tools/webMachine.ts';
import { useMachines } from '#src/connection/PlaceWord.tsx';
import { uuid } from '#src/ui/uuid.ts';
import { ScreenFrameView } from '#src/tools/ScreenFrameView.tsx';
import { SimButtons } from '#src/tools/SimButtons.tsx';
import { ScreenShotSend } from '#src/tools/ScreenShotSend.tsx';
import { useCanBringHere, useOpenHere } from '#src/tools/bringHere.ts';
import { RemoteWhere } from '#src/tools/RemoteWhere.tsx';
import { IconButton } from '#src/ui/IconButton.tsx';

export const WORD: Record<ScreenSource, string> = { browser: 'Browser', sim: 'Simulator', window: 'Window' };

/** The sources the agent has open, the one in use first. A browser it drives in a Web tab of this app shows there, not
 * here; one in the app on another Mac shows here; a window has no pictures. */
export function useScreens(agent: string) {
  // An agent's browser in a Web tab here is that tab, not a picture: its row may lag (no web_tab yet).
  const web = useSyncExternalStore(webAgents.subscribe, () => hasWebTab(webAgents.get(), agent));
  const here = useWebTabsHere();
  const list = (useAgents().data?.agents.find((a) => a.key === agent)?.screens ?? []).filter(
    (s) => s.source !== 'window' && (s.web_tab ? !here.has(s.web_tab) : !(web && s.source === 'browser')),
  );
  return [...list].sort((a, b) => Number(b.in_use) - Number(a.in_use));
}

export function ScreenTab({ agent }: { agent: string }) {
  const screens = useScreens(agent);
  const pick = usePickedScreen(agent);
  // The one the agent uses now; with none in use, the one last opened from the chat.
  const source = screens.find((s) => s.in_use)?.source ?? screens.find((s) => s.source === pick)?.source ?? screens[0]?.source ?? null;
  if (!source)
    return (
      <div className="grid min-h-0 flex-1 place-items-center">
        <span className="flex flex-col items-center gap-2 text-sm text-muted">
          <Monitor size={20} aria-hidden />
          No screen open
        </span>
      </div>
    );
  return (
    <Source
      key={source}
      agent={agent}
      source={source}
      inUse={!!screens.find((s) => s.source === source)?.in_use}
      device={screens.find((s) => s.source === source)?.device ?? null}
      platform={screens.find((s) => s.source === source)?.platform ?? null}
      passkey={!!screens.find((s) => s.source === source)?.passkey_pending}
      page={pageOf(screens.find((s) => s.source === source))}
    />
  );
}

function Source({
  agent,
  source,
  inUse,
  device,
  platform,
  passkey,
  page,
}: {
  agent: string;
  source: ScreenSource;
  inUse: boolean;
  device: string | null;
  platform: string | null;
  passkey: boolean;
  page: Page | null;
}) {
  const store = useStore();
  const name = useNameOf()(agent);
  const w = useScreen(agent, source);
  const machine = useMachine(agent);
  const several = useMachines().many;
  const on = several && machine ? [machineWord(machine)] : [];
  const take = useWrite('screen.take', agent);
  const holder = w.holder;
  const mine = !!holder && holder.kind !== 'agent' && holder.name === store.callerName;
  const other = !!holder && holder.kind !== 'agent' && !mine;
  const takeIt = () => take.mutateAsync({ agent, source, force: other, request_id: uuid() });
  const send = useScreenPress(agent, source);
  const browser = useScreens(agent).find((s) => s.source === 'browser');
  const canHere = useCanBringHere(agent, browser);
  const here = useOpenHere(agent);
  // Where the page runs: the Mac whose app holds its tab, else the agent's own machine (its own browser).
  const where = browser?.machine ?? machine?.name;
  // The bar moves the agent's own browser, taking it first as a press in the page does.
  const go = (event: ScreenInput) =>
    other
      ? toast(`${holder.name} is using it`)
      : void (async () => {
          if (!mine) await takeIt();
          await send(event);
        })().catch((e: unknown) => toast(why(e), { tone: 'warning' }));
  // A passkey the page asks for cannot reach it here: said once when it starts asking, then gone.
  useEffect(() => {
    if (passkey) toast("Passkey can't be used here");
  }, [passkey]);
  const act = w.action && ACT[w.action.kind];
  const doing = act ? `${name} is driving · ${act}` : `${name} is driving`;
  return (
    <div className="flex min-h-0 min-w-0 flex-1 flex-col">
      {page ? (
        <BrowserBar
          at={page.url}
          title={page.title ?? undefined}
          canBack={page.canBack}
          canForward={page.canForward}
          canReload={!!page.url}
          loading={page.loading}
          onGo={(g) => go({ kind: 'nav', go: g })}
          onOpen={(url) => go({ kind: 'nav', go: 'open', url })}
        >
          <ScreenShotSend agent={agent} name={name} frame={w.frame} />
          {canHere && (
            <IconButton label="Open here" busy={here.busy} disabled={here.busy} onClick={() => here.open(page.url)}>
              <MonitorDown size={14} />
            </IconButton>
          )}
          {where && <RemoteWhere machine={where} />}
        </BrowserBar>
      ) : (
        <div className="flex h-9 shrink-0 items-center gap-1 border-b border-border px-2">
          {source === 'sim' && <SimButtons agent={agent} platform={platform} holds={mine} take={takeIt} />}
          <ScreenShotSend agent={agent} name={name} frame={w.frame} />
          <BarNames names={[device ?? WORD[source], ...on]} icon="sim" from="any" />
        </div>
      )}
      <div className="relative flex min-h-0 min-w-0 flex-1 flex-col">
        {/* Who drives, as a line at the screen's edge: the agent's accent, the person's own warning; another person's none. */}
        <ScreenFrameView
          agent={agent}
          source={source}
          watched={w}
          holds={mine}
          take={takeIt}
          locked={other}
          glow={other ? null : mine ? 'warning' : 'accent'}
          badge={
            w.failed !== SAME_NETWORK_ONLY &&
            !mine && (
              <span
                role="status"
                className={`flex items-center gap-1.5 rounded-full border border-border bg-surface py-1 pr-1.5 pl-3 text-xs ${other ? 'text-muted' : 'text-accent'}`}
              >
                {other ? (
                  <Hand size={12} aria-hidden />
                ) : (
                  <MousePointerClick size={12} aria-hidden className={inUse ? 'animate-pulse motion-reduce:animate-none' : ''} />
                )}
                {other ? `${holder.name} is using it` : doing}
                <button
                  type="button"
                  aria-label="Take over"
                  title="Take over"
                  onClick={() => void takeIt()}
                  className="rounded-full p-0.5 text-muted hover:text-text"
                >
                  <X size={12} aria-hidden />
                </button>
              </span>
            )
          }
        />
      </div>
    </div>
  );
}

type Page = { url: string; title: string | null; canBack: boolean; canForward: boolean; loading: boolean };

/** The page the browser shows: its address, as a browser's bar has it, and its title; null for a simulator. */
function pageOf(
  s:
    | { source: ScreenSource; url?: string | null; title?: string | null; can_back?: boolean; can_forward?: boolean; loading?: boolean }
    | undefined,
): Page | null {
  if (!s || s.source !== 'browser') return null;
  // Not known (an agent on another machine): the buttons stay on, as the Web tab's do in a browser.
  return { url: s.url ?? '', title: s.title ?? null, canBack: s.can_back ?? true, canForward: s.can_forward ?? true, loading: !!s.loading };
}

/** What the row calls the agent's last act. */
const ACT: Record<string, string> = {
  click: 'Click',
  tap: 'Tap',
  type: 'Type',
  swipe: 'Swipe',
  scroll: 'Scroll',
  drag: 'Drag',
  select: 'Select',
  hover: 'Hover',
  press: 'Press',
  button: 'Button',
  rotate: 'Rotate',
  launch: 'Launch',
  open: 'Open',
};
