// The nearby window: what the founder stopped beside (near.ts), a panel with no tab bar in the free place (a sheet on a phone), closed as
// it walks off; its pin makes it a tab in a window that stays. What opens in it takes its place, a board's pick (HungTab.tsx) with Back.
// Enter while walking, or after a press in it, goes into its box (a pinned one's in its tab), Esc there back to walking; Esc while walking, or ×, shuts it for this stop.
import { WindowNumber } from '#src/ui/KeyCap.tsx';
import { FOCUSED, WINDOW } from '#src/ui/windows.ts';
import { chorded } from '@handline/app-core/shared';
import type { AgentLook } from '@handline/client';
import { ChevronLeft, Footprints, Pin, X } from 'lucide-react';
import { useEffect, useEffectEvent, useRef, useState } from 'react';
import { opensIn, tabIn, useCluster } from '#src/connection/clusters.tsx';
import { agentOf, askedIn } from '#src/layout/screenLayout.ts';
import { labelOf } from '#src/layout/kinds.tsx';
import { PaneAgent, PaneFocused, TabClose, type Open } from '#src/layout/openTab.tsx';
import { PANE_BAR, PANE_BODY, PaneGrip, CARRIED, type At } from '#src/layout/paneGrip.tsx';
import { hideZone, showBox, showZone } from '#src/ui/dnd.tsx';
import { GAP } from '#src/town/windows.ts';
import { newId } from '#src/layout/tree.ts';
import { TabBody } from '#src/layout/TabBody.tsx';
import { IconButton } from '#src/ui/IconButton.tsx';
import { useLayer } from '#src/ui/layers.tsx';
import { Face } from '#src/town/face.tsx';
import { notMine, PRESSABLE, type Founder } from '#src/town/founder.tsx';
import { nearOf, type Near } from '#src/town/near.ts';
import { useLaidNear } from '#src/town/nearLaid.ts';
import { useTownShown } from '#src/town/Windows.tsx';
import { atTop, thrownUp } from '#src/town/windowGrip.tsx';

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
  // Hung or taken down while the founder stands there, a thing opens or closes with no step.
  const hung = things.flatMap((t) => (t.key.startsWith('hung:') ? [t.key] : [])).join(' ');
  useEffect(() => {
    const drawn = requestAnimationFrame(look);
    return () => cancelAnimationFrame(drawn);
  }, [hung]);
  return near && (things.find((t) => t.key === near.key) ?? null);
}

/** `looks`: what each person is drawn as, for its face. `again`: a thing clicked, which comes up again if it was shut for this stop. */
export function NearWindow({
  founder,
  things,
  looks,
  again,
}: {
  founder: Founder;
  things: Near[];
  looks: ReadonlyMap<string, AgentLook>;
  again: { key: string } | null;
}) {
  const { show, pin, shows, keeps, narrow, nearBox, nearUp, nearKeys, nearHold, nearMove, paneOf } = useTownShown();
  const [carried, setCarried] = useState(false);
  const [shift, setShift] = useState<At>({ x: 0, y: 0 });
  const here = useCluster();
  const near = useNear(founder, things);
  // Shut by Esc or ×: stays shut while the founder is beside the same thing.
  const [shut, setShut] = useState<string | null>(null);
  if (shut && shut !== near?.key) setShut(null);
  const [heard, setHeard] = useState(again);
  if (heard !== again) {
    setHeard(again);
    if (again?.key === shut) setShut(null);
  }
  // What was picked in a board's list, shown in the list's place for as long as the founder is beside that board.
  const [picked, setPicked] = useState<{ key: string; opens: string; title: string } | null>(null);
  if (picked && picked.key !== near?.key) setPicked(null);
  // Kept as a tab, it is that tab's, and the board is done with for this stop.
  if (picked && near && keeps(picked.opens)) {
    setPicked(null);
    setShut(near.key);
  }
  const pinned = !!near && keeps(near.opens);
  // Beside something already in a tab bar, that tab comes up, unless it is up already.
  const bringUp = useEffectEvent((key: string) => {
    const n = things.find((t) => t.key === key);
    if (n && !shows(n.opens)) show(n.opens, n.title);
  });
  const key = pinned ? near.key : null;
  const [seen, setSeen] = useState(key);
  if (seen !== key) {
    setSeen(key);
    // A tab bar that held it closed beside it shuts the window too, so a Close does not bring it straight back.
    if (seen && !key && seen === near?.key) setShut(seen);
  }
  useEffect(() => {
    if (key) bringUp(key);
  }, [key]);
  // Clicked again while beside it, too.
  const clicked = useEffectEvent((it: string) => it === key && bringUp(it));
  useEffect(() => {
    if (again) clicked(again.key);
  }, [again]);
  const open = !!near && !pinned && shut !== near.key;
  const root = useRef<HTMLDivElement>(null);
  // Esc and Cmd-W shut it, last, as in a tab bar: a key the chat takes first (closing a list) does not shut the window.
  useLayer({ close: () => near && setShut(near.key), on: open, escOnly: !nearKeys });
  // Where no place is free, it is a preview tab in a window's tab bar (nearTab.ts), which then holds its box.
  const tabbed = open && !narrow && !!nearBox.pane;
  const body = (pane = '') => document.querySelector<HTMLElement>(`[${PANE_BODY}="${CSS.escape(pane)}"]`);
  // Pinned, its box is in the tab bar that has it on top.
  const box = () => (pinned ? body(paneOf(near.opens)) : tabbed ? body(nearBox.pane) : root.current);
  useEnterTypes(box, open || pinned);
  useEscapeWalks(box, open || pinned);
  // What it shows as a tab, a new one each time it comes up: pinned, that tab stays, its page as it was.
  const showing = open ? `${near.key} ${picked?.opens ?? ''}` : null;
  const [made, setMade] = useState({ showing, id: newId() });
  if (made.showing !== showing) setMade({ showing, id: newId() });
  const shown = near && {
    id: made.id,
    opens: opensIn(here, picked?.opens ?? near.opens),
    title: picked?.title ?? near.title,
  };
  useLaidNear(open ? shown : null);
  const report = useEffectEvent((up: boolean) => {
    // The provider adds the cluster to what it opens (ShownIn).
    nearUp(up && near && shown ? { ...shown, opens: picked?.opens ?? near.opens, shut: () => setShut(near.key) } : null);
  });
  const reported = open && !narrow ? made.id : null;
  useEffect(() => {
    report(!!reported);
    return () => report(false);
  }, [reported, near?.opens, near?.title]);
  // Up, or turned to someone else, it has the keys as a window brought up has them; gone, it gives them back.
  const hold = useEffectEvent(nearHold);
  const upKey = open ? near.key : null;
  useEffect(() => {
    hold(!!upKey);
    return () => hold(false);
  }, [upKey]);
  if (!open || tabbed || !shown) return null;
  const p = near.person;
  const openHere = (opens: string, title: string, from?: string | null) => {
    show(opens, title, { side: nearBox.side, from });
    setShut(near.key);
  };
  const look = p && looks.get(p.key);
  const agent = agentOf(shown.opens);
  const { tab, cluster } = tabIn(shown);
  const pinShown = () => pin(picked?.opens ?? near.opens, shown.title, { side: nearBox.side, id: shown.id });
  // A thing pressed in a board's list takes the list's place, unless a tab has it; what anything else links to opens in a tab.
  const listed = near.opens.startsWith('hung:') && !picked;
  const openFrom: Open = (opens, how, made) => {
    if (listed && how === 'here' && !keeps(opens)) return setPicked({ key: near.key, opens, title: labelOf(opens) });
    openHere(opens, labelOf(opens), made?.from === undefined ? askedIn(opens, agent).from : made.from);
  };
  const frame = narrow ? 'inset-x-0 bottom-0 h-1/2 border-t' : 'rounded-md border shadow-xl top-4 bottom-4';
  const placed = narrow ? undefined : { [nearBox.align]: nearBox.inset + GAP };
  // Over a tab bar, it is pinned there; over the town, it keeps the end of the free place nearer the pointer; anywhere else it goes back.
  const endAt = (p: At): 'left' | 'right' | null => {
    const room = root.current?.closest('[data-drop-area]')?.getBoundingClientRect();
    if (!room || !inRoom(p, room)) return null;
    return p.x < (room.left + room.right) / 2 ? 'left' : 'right';
  };
  const barAt = (p: At) =>
    document
      .elementsFromPoint(p.x, p.y)
      .find((e) => !e.closest(`[${CARRIED}]`))
      ?.closest<HTMLElement>(`[${PANE_BAR}]`);
  const carry = (on: boolean) => {
    setCarried(on);
    if (!on) setShift({ x: 0, y: 0 });
  };
  // At the town's top edge, or thrown up, it is let go as a window of its own that has all the room: its tab is pinned and the Nearby is gone.
  const topAt = (p: At) => {
    const room = root.current?.closest('[data-drop-area]')?.getBoundingClientRect();
    return !!room && atTop(p, room) ? room : null;
  };
  const aim = (p: At) => {
    const bar = barAt(p);
    const end = endAt(p);
    const top = topAt(p);
    if (top) showBox({ left: top.left, top: top.top, width: top.width, height: top.height });
    else if (bar) showZone(bar, 'center');
    else if (end) showBox(nearMove.boxOf(end));
    else hideZone();
    return true;
  };
  const dropped = (_d: unknown, p: At, speed: At) => {
    const bar = barAt(p)?.getAttribute(PANE_BAR);
    const end = endAt(p);
    if ((topAt(p) || (thrownUp(speed) && !bar)) && endAt(p))
      nearMove.fill({ opens: picked?.opens ?? near.opens, title: shown.title, id: shown.id });
    else if (bar) nearMove.pinTo({ opens: picked?.opens ?? near.opens, title: shown.title, pane: bar, id: shown.id });
    else if (end) nearMove.set(end);
  };
  return (
    <div
      ref={root}
      data-no-walk
      onPointerDownCapture={() => nearHold(true)}
      onFocusCapture={() => nearHold(true)}
      {...{ [WINDOW]: '', ...(nearKeys && { [FOCUSED]: '' }), ...(carried && { [CARRIED]: '' }) }}
      tabIndex={-1}
      className={`pointer-events-auto absolute z-40 flex flex-col overflow-hidden bg-bg outline-none border-border ${frame} ${nearKeys ? '' : 'unfocused'}`}
      // A layer of its own, as a floating window's (FloatWindow.tsx).
      style={{
        width: narrow ? undefined : nearBox.width,
        willChange: 'opacity',
        ...placed,
        transform: carried ? `translate(${shift.x}px, ${shift.y}px)` : undefined,
      }}
    >
      {!narrow && (
        <PaneGrip
          label={shown.title}
          carries={{ pane: 'near', tab: 'near' }}
          hint="Drag to move"
          aim={aim}
          onDrop={dropped}
          onCarry={carry}
          onMove={setShift}
        />
      )}
      <div className="flex h-10 shrink-0 items-center gap-2 border-b border-border pr-1.5 pl-3 text-sm">
        {look && <Face look={look} size={20} />}
        {picked && (
          <IconButton label="Back" onClick={() => setPicked(null)} className="-ml-1.5">
            <ChevronLeft size={14} />
          </IconButton>
        )}
        <span className="truncate font-medium">{p?.name ?? shown.title}</span>
        <span className="flex shrink-0 items-center gap-1 rounded-sm bg-surface px-1.5 py-0.5 text-xs text-muted">
          <Footprints size={12} />
          Nearby
        </span>
        <span className="flex-1" />
        <WindowNumber />
        <IconButton label="Pin" onClick={pinShown}>
          <Pin size={14} />
        </IconButton>
        <IconButton label="Close" onClick={() => setShut(near.key)}>
          <X size={14} />
        </IconButton>
      </div>
      <div className="@container relative flex min-h-0 flex-1">
        <PaneFocused.Provider value={nearKeys}>
          <PaneAgent.Provider value={agent}>
            <TabClose.Provider value={() => setShut(near.key)}>
              <TabBody
                tab={tab}
                cluster={cluster}
                who={agentOf(picked?.opens ?? near.opens)}
                onOpen={openFrom}
                onChoose={(opens, title) => openHere(opensIn(cluster, opens), title)}
                onLeave={() => setShut(near.key)}
              />
            </TabClose.Provider>
          </PaneAgent.Provider>
        </PaneFocused.Provider>
      </div>
    </div>
  );
}

const inRoom = (p: At, r: DOMRect) => p.x >= r.left && p.x <= r.right && p.y >= r.top && p.y <= r.bottom;

/** While `on`, Enter pressed while walking, or in the window (on nothing that takes it), puts the caret in the box of the window in `root`. */
function useEnterTypes(root: () => HTMLElement | null, on: boolean) {
  const find = useEffectEvent(root);
  useEffect(() => {
    if (!on) return;
    const down = (e: KeyboardEvent) => {
      const plain = e.key === 'Enter' && !e.isComposing && !e.shiftKey && !chorded(e);
      if (!plain || e.defaultPrevented) return;
      const at = find();
      // A tab bar's focus is on its pane, round the body that has the box.
      const around = at?.closest('[data-pane]') ?? at;
      // In the window itself, pressed to read say, walking's keys are not to be had: Enter still goes into its box.
      const inside = e.target instanceof HTMLElement && !!around?.contains(e.target) && !e.target.matches('input, textarea, select');
      if (!inside && notMine(e.target)) return;
      if (e.target instanceof Element && e.target.closest(PRESSABLE)) return;
      const box = at?.querySelector<HTMLTextAreaElement>('textarea:not([disabled])');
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
