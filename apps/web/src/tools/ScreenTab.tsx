// An agent's screen (its browser, its simulator), live beside its chat: watch what it clicks and types; a press in it takes it over.
import { useAgents, useNameOf, useScreen, useWrite } from '@handline/app-data';
import { useStore } from '@handline/app-react';
import type { ScreenSource } from '@handline/client';
import { Globe, Hand, Monitor, MousePointerClick, Smartphone } from 'lucide-react';
import { useSyncExternalStore } from 'react';
import { usePickedScreen } from '#src/tools/screenPick.ts';
import { hasWebTab, webAgents } from '#src/tools/webAgents.ts';
import { uuid } from '#src/ui/uuid.ts';
import { ScreenFrameView } from '#src/tools/ScreenFrameView.tsx';
import { SimButtons } from '#src/tools/SimButtons.tsx';
import { ScreenShotSend } from '#src/tools/ScreenShotSend.tsx';

export const WORD: Record<ScreenSource, string> = { browser: 'Browser', sim: 'Simulator', window: 'Window' };

/** The sources the agent has open, the one in use first. A browser it drives in the app's Web tab shows there, not here; a window has no pictures. */
export function useScreens(agent: string) {
  // An agent's browser in a Web tab here is that tab, not a picture: its row may lag (no web_tab yet, or after a let go).
  const web = useSyncExternalStore(webAgents.subscribe, () => hasWebTab(webAgents.get(), agent));
  const list = (useAgents().data?.agents.find((a) => a.key === agent)?.screens ?? []).filter(
    (s) => s.source !== 'window' && !s.web_tab && !(web && s.source === 'browser'),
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
    />
  );
}

function Source({
  agent,
  source,
  inUse,
  device,
  platform,
}: {
  agent: string;
  source: ScreenSource;
  inUse: boolean;
  device: string | null;
  platform: string | null;
}) {
  const store = useStore();
  const name = useNameOf()(agent);
  const w = useScreen(agent, source);
  const take = useWrite('screen.take', agent);
  const holder = w.holder;
  const mine = !!holder && holder.kind !== 'agent' && holder.name === store.callerName;
  const other = !!holder && holder.kind !== 'agent' && !mine;
  const takeIt = () => take.mutateAsync({ agent, source, force: other, request_id: uuid() });
  const act = w.action && ACT[w.action.kind];
  const doing = act ? `${name} · ${act}` : name;
  return (
    <div className="flex min-h-0 min-w-0 flex-1 flex-col">
      <div className="flex h-9 shrink-0 items-center gap-1 border-b border-border px-2">
        {source === 'sim' && <SimButtons agent={agent} platform={platform} holds={mine} take={takeIt} />}
        <span className="flex min-w-0 flex-1 items-center gap-1.5 px-2 text-sm">
          {source === 'sim' ? (
            <Smartphone size={14} aria-hidden className="shrink-0 text-muted" />
          ) : (
            <Globe size={14} aria-hidden className="shrink-0 text-muted" />
          )}
          <span className="truncate">{device ?? WORD[source]}</span>
        </span>
        <span
          role="status"
          className={`flex shrink-0 items-center gap-1.5 px-1 text-xs ${mine ? 'text-warning' : other ? 'text-muted' : 'text-accent'}`}
        >
          {mine || other ? (
            <Hand size={12} aria-hidden />
          ) : (
            <MousePointerClick size={12} aria-hidden className={inUse ? 'animate-pulse motion-reduce:animate-none' : ''} />
          )}
          {mine ? 'You have it' : other ? `${holder.name} has it` : doing}
        </span>
        <ScreenShotSend agent={agent} name={name} frame={w.frame} />
      </div>
      <div className="relative flex min-h-0 min-w-0 flex-1 flex-col">
        {/* Who drives, as a glow at the screen's edge: the agent's accent, the person's own warning; another person's none. */}
        <ScreenFrameView
          agent={agent}
          source={source}
          watched={w}
          holds={mine}
          take={takeIt}
          glow={other ? null : mine ? 'warning' : 'accent'}
        />
      </div>
    </div>
  );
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
