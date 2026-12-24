// What a web tab shows over its page while an agent holds it: who uses it (AgentHold), the agent's cursor where it last pressed or
// typed, and the outline of what it looks at. Drawn in the page's marks layer, which takes no click but the label's.
import { useNameOf, useWrite } from '@handline/app-data';
import { useEffect, useRef, useState, useSyncExternalStore } from 'react';
import { IDLE_MS, LOOK_MS, webAgents, type Driven, type Look } from '#src/tools/webAgents.ts';
import { actWord, AgentHold, useIdleSince } from '#src/ui/AgentHold.tsx';
import { useStopUse } from '#src/tools/useStopUse.ts';
import { useHeldByPhone } from '#src/tools/phoneHold.ts';
import { uuid } from '#src/ui/uuid.ts';

/** Acts that press or type move the cursor there; typing also outlines the field. Others outline the target for a while. */
const PRESS = new Set(['click', 'drag', 'tap', 'upload', 'download']);
const TYPE = new Set(['type', 'select']);
type Box = NonNullable<Look['box']>;
type At = { box: Box; at: number; press: boolean };

export function WebDrive({ tab }: { tab: string }) {
  const d = useSyncExternalStore(webAgents.subscribe, () => webAgents.get().tabs[tab]);
  const onPhone = useHeldByPhone(d?.agent, tab);
  if (!d?.agent) return null;
  if (onPhone) return <OnPhone agent={d.agent} />;
  // A press anywhere in the window outside the page gives a held page back: Give back is one such press.
  if (d.held) return <AgentHold agent={d.agent} holder={{ kind: 'you' }} onGiveBack={() => {}} />;
  return <Driving key={d.agent} d={d} agent={d.agent} />;
}

/** The iPhone holds the page: Take back is screen.take without a view, which returns the tab to its size here. */
function OnPhone({ agent }: { agent: string }) {
  const take = useWrite('screen.take', agent);
  return (
    <AgentHold
      agent={agent}
      holder={{ kind: 'device' }}
      onTake={() => void take.mutateAsync({ agent, source: 'browser', force: true, request_id: uuid() })}
    />
  );
}

/** One agent's marks: a new agent starts with no cursor. */
function Driving({ d, agent }: { d: Driven; agent: string }) {
  const name = useNameOf()(agent);
  const look = d.look;
  const at = useLastAt(look);
  const outline = useFresh(look && !PRESS.has(look.act) ? look : null);
  const dim = useDim(d, at);
  const idle = useIdleSince(look?.at ?? null, IDLE_MS);
  const stopUse = useStopUse(agent, 'browser');
  return (
    <div className="absolute inset-0">
      {outline?.box && <Outline box={outline.box} />}
      {at && <Cursor at={at} name={name} dim={dim} />}
      <AgentHold
        agent={agent}
        holder={{ kind: stopUse.stopped ? 'stopped' : 'agent' }}
        act={actWord(look?.act)}
        idle={idle}
        onStop={stopUse.stop}
        onUndo={stopUse.undo}
      />
    </div>
  );
}

/** Where the agent last pressed or typed, kept until it acts there again. */
function useLastAt(look: Look | null): At | null {
  const [seen, setSeen] = useState<Look | null>(null);
  const [at, setAt] = useState<At | null>(null);
  if (look !== seen) {
    setSeen(look);
    if (look?.box && (PRESS.has(look.act) || TYPE.has(look.act))) setAt({ box: look.box, at: look.at, press: PRESS.has(look.act) });
  }
  return at;
}

/** A look until LOOK_MS after it came; typing keeps its field outlined. */
function useFresh(look: Look | null) {
  const [gone, setGone] = useState<Look | null>(null);
  useEffect(() => {
    if (!look || TYPE.has(look.act)) return;
    const t = setTimeout(() => setGone(look), Math.max(0, look.at + LOOK_MS - Date.now()));
    return () => clearTimeout(t);
  }, [look]);
  return look === gone ? null : look;
}

/** Dim once IDLE_MS passed with no act, or the person acted on the page since the agent's last act. */
function useDim(d: Driven, at: At | null): boolean {
  const [idle, setIdle] = useState<At | null>(null);
  useEffect(() => {
    if (!at) return;
    const t = setTimeout(() => setIdle(at), Math.max(0, at.at + IDLE_MS - Date.now()));
    return () => clearTimeout(t);
  }, [at]);
  return !!at && (idle === at || (d.touched ?? 0) > at.at);
}

function Outline({ box }: { box: Box }) {
  return (
    <div
      className="absolute rounded-md border-2 border-accent"
      style={{ left: box.x - 3, top: box.y - 3, width: box.width + 6, height: box.height + 6 }}
    />
  );
}

/** The pointer glides from its last point (reduced motion: jumps) and gives a short press where it presses. */
function Cursor({ at, name, dim }: { at: At; name: string; dim: boolean }) {
  const ref = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (!at.press || matchMedia('(prefers-reduced-motion: reduce)').matches) return;
    ref.current?.animate([{ transform: 'scale(1)' }, { transform: 'scale(0.8)' }, { transform: 'scale(1)' }], {
      duration: 200,
      delay: 250,
    });
  }, [at]);
  return (
    <div
      className="absolute transition-all duration-250 ease-out motion-reduce:transition-none"
      style={{ left: at.box.x + at.box.width / 2, top: at.box.y + at.box.height / 2, opacity: dim ? 0.3 : 0.6 }}
    >
      <div ref={ref} className="origin-top-left">
        <Arrow />
      </div>
      <span className="absolute top-8 left-5 rounded-md bg-accent px-2 py-0.5 text-sm whitespace-nowrap text-accent-fg">{name}</span>
    </div>
  );
}

/** A pointer arrow as people's cursors are drawn in shared editors: filled, with a light edge so it reads on any page. */
function Arrow() {
  return (
    <svg width="29" height="38" viewBox="0 0 24 32" className="-translate-x-0.5 -translate-y-0.5">
      <path
        d="M3 2 L3 25 L9 19.5 L13 28.5 L17 26.8 L13 18 L21 18 Z"
        className="fill-accent stroke-bg"
        strokeWidth="2"
        strokeLinejoin="round"
      />
    </svg>
  );
}
