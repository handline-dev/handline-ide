// The nearby window: what the founder stopped beside (near.ts), a panel with no tab bar in the free place (a sheet on a phone); what opens
// in it takes its place, never moving it over the other window. It follows the founder and closes as it walks off; its pin makes it a tab
// in a window that stays. Enter while walking goes into its box, Esc there back to walking; Esc while walking, or ×, shuts it for this stop.
import { chorded } from '@handline/app-core/shared';
import type { AgentLook } from '@handline/client';
import { Footprints, Pin, X } from 'lucide-react';
import { useEffect, useEffectEvent, useLayoutEffect, useRef, useState } from 'react';
import { opensIn, tabIn, useCluster } from '#src/connection/clusters.tsx';
import { agentOf, askedIn } from '#src/layout/screenLayout.ts';
import { labelOf } from '#src/layout/kinds.tsx';
import { PaneAgent, PaneFocused, PaneTakes, TabClose } from '#src/layout/openTab.tsx';
import { PANE_BODY } from '#src/layout/paneGrip.tsx';
import { TabBody } from '#src/layout/TabBody.tsx';
import { IconButton } from '#src/ui/IconButton.tsx';
import { useLayer } from '#src/ui/layers.tsx';
import { Face } from '#src/town/face.tsx';
import { notMine, type Founder } from '#src/town/founder.tsx';
import { dropNear, keeping, keepNear, stepTown, type NearStop } from '#src/town/history.ts';
import { nearOf, type Near } from '#src/town/near.ts';
import { useTownShown } from '#src/town/Windows.tsx';

/** What the founder is beside, kept as it walks; its person as `things` has it now. */
export function useNear(founder: Founder, things: Near[]): Near | null {
  const [near, setNear] = useState<Near | null>(null);
  const look = useEffectEvent(() =>
    setNear((was) => {
      const now = nearOf({ me: founder.get(), things, was });
      return now?.key === was?.key ? was : now;
    }),
  );
  useEffect(() => {
    // Where it already stands counts once the office is drawn, before it takes a step.
    const first = requestAnimationFrame(look);
    const off = founder.subscribe(look);
    return () => {
      cancelAnimationFrame(first);
      off();
    };
  }, [founder]);
  return near && (things.find((t) => t.key === near.key) ?? null);
}

/** `looks`: what each person is drawn as, for its face. */
export function NearWindow({ founder, things, looks }: { founder: Founder; things: Near[]; looks: ReadonlyMap<string, AgentLook> }) {
  const { show, pin, shows, keeps, narrow, nearBox, nearUp, nearKeys, nearHold, brought, takeBrought } = useTownShown();
  const here = useCluster();
  const near = useNear(founder, things);
  // Shut by Esc or ×: stays shut while the founder is beside the same thing.
  const [shut, setShut] = useState<string | null>(null);
  const shutFor = (key: string) => {
    setShut(key);
    dropNear(key);
  };
  if (shut && shut !== near?.key) setShut(null);
  const pinned = !!near && keeps(near.opens);
  // Beside something already in a tab bar, that tab comes up, unless it is up already.
  const bringUp = useEffectEvent((key: string) => {
    const n = things.find((t) => t.key === key);
    if (n && !shows(n.opens)) show(n.opens, n.title);
  });
  const key = pinned ? near.key : null;
  const [seen, setSeen] = useState<{ key: string | null; brought: typeof brought }>({ key, brought: null });
  if (seen.key !== key || seen.brought !== brought) {
    setSeen({ key, brought });
    // Back to a step left from it opens it again, and Forward shuts it. A tab bar that held it closed beside it shuts the window too, so a
    // Close does not bring it straight back.
    if (brought && seen.brought !== brought) {
      if (brought.near && brought.near.key === near?.key) setShut(brought.near.up ? null : near.key);
    } else if (seen.key && !key && seen.key === near?.key) setShut(seen.key);
  }
  useEffect(() => {
    if (key) bringUp(key);
  }, [key]);
  const open = !!near && !pinned && shut !== near.key;
  const root = useRef<HTMLDivElement>(null);
  // Esc and Cmd-W shut it, last, as in a tab bar: a key the chat takes first (closing a list) does not shut the window.
  useLayer({ close: () => near && shutFor(near.key), on: open, escOnly: !nearKeys });
  // Where no place is free, it is a preview tab in a window's tab bar (nearTab.ts), which then holds its box.
  const tabbed = open && !narrow && !!nearBox.pane;
  const box = () => (tabbed ? document.querySelector<HTMLElement>(`[${PANE_BODY}="${CSS.escape(nearBox.pane ?? '')}"]`) : root.current);
  useEnterTypes(box, open);
  useEscapeWalks(box, open);
  const upKey = open && !narrow ? near.key : null;
  const report = useEffectEvent((up: boolean) => nearUp(up && near ? { ...near, shut: () => shutFor(near.key) } : null));
  useEffect(() => {
    report(!!upKey);
    return () => report(false);
  }, [upKey, near?.opens, near?.title]);
  // Up, or turned to someone else, it has the keys as a window brought up has them; gone, it gives them back.
  const hold = useEffectEvent(nearHold);
  const showing = open ? near.key : null;
  useEffect(() => {
    hold(!!showing);
    return () => hold(false);
  }, [showing]);
  const stop = near && { key: near.key, opens: near.opens, title: near.title, side: nearBox.side };
  /** Back to a step left from it, the founder gone from its thing since: that comes up as a window in its place. */
  const land = useEffectEvent((s: NearStop) => {
    if (nearOf({ me: founder.get(), things, was: near })?.key === s.key) return setShut(s.up ? null : s.key);
    if (!s.up) return;
    dropNear(s.key);
    if (!keeps(s.opens)) pin(s.opens, s.title, narrow ? 'right' : s.side);
  });
  const before = useRef<{ beside?: string; pinned: string | null; up: typeof stop }>({ pinned: null, up: null });
  const follow = useEffectEvent(() => {
    const was = before.current;
    before.current = { beside: near?.key, pinned: key, up: open ? stop : null };
    if (brought) {
      takeBrought();
      const s = brought.near;
      // An office just gone back into knows what the founder is beside a frame later (useNear).
      if (s && keeping(s) && s.key !== near?.key) requestAnimationFrame(() => land(s));
      return;
    }
    if (was.beside && was.beside !== near?.key) dropNear(was.beside);
    if (key && was.up?.key === key) keepNear(was.up);
    if (near && !key && was.pinned === near.key) dropNear(near.key);
  });
  useLayoutEffect(() => follow(), [near?.key, key, showing, brought]);
  if (!open || tabbed) return null;
  const p = near.person;
  const openHere = (opens: string, title: string, from?: string | null) => {
    stepTown();
    if (stop) keepNear(stop);
    show(opens, title, { side: nearBox.side, from });
    setShut(near.key);
  };
  const look = p && looks.get(p.key);
  const agent = agentOf(opensIn(here, near.opens));
  const { tab, cluster } = tabIn({ id: `near:${near.key}`, title: near.title, opens: opensIn(here, near.opens) });
  const frame = narrow
    ? 'inset-x-0 bottom-0 h-1/2 border-t'
    : `rounded-md border shadow-xl ${nearBox.side === 'left' ? 'left-4' : 'right-4'} top-4 bottom-4`;
  return (
    <div
      ref={root}
      data-no-walk
      onPointerDownCapture={() => nearHold(true)}
      onFocusCapture={() => nearHold(true)}
      className={`pointer-events-auto absolute z-40 flex flex-col overflow-hidden border-border bg-bg ${frame} ${nearKeys ? '' : 'unfocused'}`}
      // A layer of its own, as a floating window's (FloatWindow.tsx).
      style={{ width: narrow ? undefined : nearBox.width, willChange: 'opacity' }}
    >
      <div className="flex h-10 shrink-0 items-center gap-2 border-b border-border pr-1.5 pl-3 text-sm">
        {look && <Face look={look} size={20} />}
        <span className="truncate font-medium">{p?.name ?? near.title}</span>
        <span className="flex shrink-0 items-center gap-1 rounded-sm bg-surface px-1.5 py-0.5 text-xs text-muted">
          <Footprints size={12} />
          Nearby
        </span>
        <span className="flex-1" />
        <IconButton label="Pin" onClick={() => pin(near.opens, near.title, nearBox.side)}>
          <Pin size={14} />
        </IconButton>
        <IconButton label="Close" onClick={() => shutFor(near.key)}>
          <X size={14} />
        </IconButton>
      </div>
      <div className="@container relative flex min-h-0 flex-1">
        <PaneFocused.Provider value={nearKeys}>
          <PaneTakes.Provider value={() => nearHold(true)}>
            <PaneAgent.Provider value={agent}>
              <TabClose.Provider value={() => shutFor(near.key)}>
                <TabBody
                  tab={tab}
                  cluster={cluster}
                  who={agentOf(near.opens)}
                  onOpen={(opens, _how, made) =>
                    openHere(opens, labelOf(opens), made?.from === undefined ? askedIn(opens, agent).from : made.from)
                  }
                  onChoose={(opens, title) => openHere(opens, title)}
                  onLeave={() => shutFor(near.key)}
                />
              </TabClose.Provider>
            </PaneAgent.Provider>
          </PaneTakes.Provider>
        </PaneFocused.Provider>
      </div>
    </div>
  );
}

/** What Enter presses on its own, and so keeps. */
const PRESSABLE = 'button, a, [role="button"], [role="tab"], [tabindex]:not([tabindex="-1"])';

/** While `on`, Enter pressed while walking (on nothing that takes it) puts the caret in the box of the window in `root`. */
function useEnterTypes(root: () => HTMLElement | null, on: boolean) {
  const find = useEffectEvent(root);
  useEffect(() => {
    if (!on) return;
    const down = (e: KeyboardEvent) => {
      const plain = e.key === 'Enter' && !e.isComposing && !e.shiftKey && !chorded(e);
      if (!plain || notMine(e.target)) return;
      if (e.target instanceof Element && e.target.closest(PRESSABLE)) return;
      const box = find()?.querySelector<HTMLTextAreaElement>('textarea:not([disabled])');
      if (!box) return;
      e.preventDefault();
      box.focus();
    };
    window.addEventListener('keydown', down);
    return () => window.removeEventListener('keydown', down);
  }, [on]);
}

/** While `on`, Esc in the box of the window in `root` gives the keys back to walking, before the box hears it: here it never stops the
 *  agent at work (its stop button does) or shuts the window. */
function useEscapeWalks(root: () => HTMLElement | null, on: boolean) {
  const find = useEffectEvent(root);
  useEffect(() => {
    if (!on) return;
    // Found as the key comes: a tab bar's body is drawn anew as its window splits or joins.
    const down = (e: KeyboardEvent) => {
      if (e.key !== 'Escape' || e.isComposing || !(e.target instanceof HTMLTextAreaElement) || !find()?.contains(e.target)) return;
      e.preventDefault();
      e.stopPropagation();
      e.target.blur();
    };
    document.addEventListener('keydown', down, { capture: true });
    return () => document.removeEventListener('keydown', down, { capture: true });
  }, [on]);
}
