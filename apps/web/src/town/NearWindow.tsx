// The nearby window: what the founder stopped beside (near.ts), a panel with no tab bar in the free place (a sheet on a phone), closed as
// it walks off; pinned, by its pin or a link pressed in it (nearGo.ts), it is a tab in a window that stays. A board's pick takes its place.
// Enter while walking, or after a press in it, goes into its box (a pinned one's in its tab), Esc there back to walking; Esc while walking, or ×, shuts it for this stop.
import { WindowNumber } from '#src/ui/KeyCap.tsx';
import { FOCUSED, WINDOW } from '#src/ui/windows.ts';
import { keyLabel, keysOf } from '@handline/app-core/shared';
import type { AgentLook } from '@handline/client';
import { ChevronLeft, Footprints, Pin, X } from 'lucide-react';
import { useEffect, useEffectEvent, useRef, useState, type ReactNode } from 'react';
import { opensIn, tabIn, useCluster } from '#src/connection/clusters.tsx';
import { agentOf, askedIn } from '#src/layout/screenLayout.ts';
import { labelOf } from '#src/layout/kinds.tsx';
import { useNearGo } from '#src/town/nearGo.ts';
import type { From } from '#src/layout/webFrom.ts';
import { PaneAgent, PaneFocused, TabClose, type Open } from '#src/layout/openTab.tsx';
import { PANE_BAR, PANE_BODY, PaneGrip, CARRIED, type At } from '#src/layout/paneGrip.tsx';
import { hideZone, showBox, showZone } from '#src/ui/dnd.tsx';
import { GAP } from '#src/town/windows.ts';
import { newId } from '#src/layout/tree.ts';
import { TabBody } from '#src/layout/TabBody.tsx';
import { IconButton } from '#src/ui/IconButton.tsx';
import { useLayer } from '#src/ui/layers.tsx';
import { Face } from '#src/town/face.tsx';
import type { Founder } from '#src/town/founder.tsx';
import { nearOf, type Near } from '#src/town/near.ts';
import { useEnterTypes, useEscapeWalks, useWalkKey } from '#src/town/nearKeys.ts';
import { TypeHint } from '#src/town/TypeHint.tsx';
import { DeskRow, resetDeskPage, useDeskPage } from '#src/town/DeskRow.tsx';
import { DESK_TITLE, deskTabId } from '#src/town/deskTab.ts';
import { useLaidNear } from '#src/town/nearLaid.ts';
import { useTownShown } from '#src/town/Windows.tsx';
import { atTop, thrownUp } from '#src/town/windowGrip.tsx';
import { Arriving } from '#src/town/arrive.tsx';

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
  const { show, shows, keeps, narrow, nearBox, nearUp, nearKeys, nearHold, nearMove, paneOf } = useTownShown();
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
  // At the founder's desk it shows the page its row has chosen, and opens whether or not a tab holds that: the row is there only.
  const desk = near?.key === 'mine';
  const page = useDeskPage();
  useEffect(resetDeskPage, [near?.key]);
  // Kept as a tab while it shows it (its pin, a click on the desk), it is done with for this stop.
  const held = desk ? { page, kept: keeps(page) } : null;
  const [wasHeld, setWasHeld] = useState(held);
  if (wasHeld?.page !== held?.page || wasHeld?.kept !== held?.kept) {
    setWasHeld(held);
    if (held?.kept && wasHeld?.page === held.page) setShut(near!.key);
  }
  const at = near && (desk ? page : near.opens);
  const pinned = !!near && !desk && keeps(near.opens);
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
  // Drawn quieter till the focus is in it: which of what it has shown the focus is in.
  const [focused, setFocused] = useState('');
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
  const showing = open ? `${near.key} ${picked?.opens ?? (desk ? page : '')}` : null;
  const makeId = () => (desk ? deskTabId(newId()) : newId());
  const [made, setMade] = useState({ showing, id: makeId() });
  if (made.showing !== showing) setMade({ showing, id: makeId() });
  const bare = picked?.opens ?? at;
  const shown = near && {
    id: made.id,
    opens: opensIn(here, bare!),
    title: picked?.title ?? (desk ? labelOf(page) : near.title),
  };
  useLaidNear(open ? shown : null);
  const report = useEffectEvent((up: boolean) => {
    // The provider adds the cluster to what it opens (ShownIn).
    nearUp(up && near && shown ? { ...shown, opens: bare!, shut: () => setShut(near.key) } : null);
  });
  const reported = open && !narrow ? made.id : null;
  useEffect(() => {
    report(!!reported);
    return () => report(false);
  }, [reported, near?.opens, near?.title, made.id]);
  // Up, or turned to someone else, it has the keys as a window brought up has them; gone, it gives them back.
  const hold = useEffectEvent(nearHold);
  const upKey = open ? near.key : null;
  useEffect(() => {
    hold(!!upKey);
    return () => hold(false);
  }, [upKey]);
  // Pinned, the desk's page is done with for this stop, though a tab may have held it already.
  const deskPinned = () => desk && setShut(near.key);
  const what = shown ? { opens: shown.opens, title: shown.title, id: shown.id } : null;
  // At the end it is drawn at, where no window is beside it there.
  const pinSide = nearBox.inset ? nearBox.side : nearBox.align;
  const { kept, keptNow, pinShown, follow, choose } = useNearGo({ open, what, side: pinSide, desk, shut: () => setShut(near!.key) });
  useWalkKey('town.pin', pinShown, open);
  // A phone's sheet comes with no motion, as its windows do.
  const framed = (panel: ReactNode) =>
    narrow ? (
      panel
    ) : (
      <Arriving side={nearBox.align} instant={kept || tabbed}>
        {panel}
      </Arriving>
    );
  if (!open || tabbed || !shown) return framed(null);
  const p = near.person;
  const openHere = (opens: string, title: string, { from, running }: From = {}) => {
    show(opens, title, { side: nearBox.side, from, running });
    setShut(near.key);
  };
  const look = p && looks.get(p.key);
  const agent = agentOf(shown.opens);
  const { tab, cluster } = tabIn(shown);
  // A thing pressed in a board's list takes the list's place, unless a tab has it; what anything else links to opens in a tab.
  const listed = near.opens.startsWith('hung:') && !picked;
  // What has the focus in it, whichever page the desk's row has chosen.
  const holding = `${near.key} ${picked?.opens ?? ''}`;
  const openFrom: Open = (opens, how, made) => {
    if (listed && how === 'here' && !keeps(opens)) return setPicked({ key: near.key, opens, title: labelOf(opens) });
    const to = opensIn(cluster, opens);
    // Only a plain press pins: what opens beside (by a key, or by itself) leaves no window behind.
    if (how && how !== 'here') {
      const from = made?.from === undefined ? askedIn(to, agent).from : made.from;
      return openHere(to, labelOf(opens), { from, running: made?.running });
    }
    follow(to, how, made);
  };
  // A route replaced is the page's own doing, not a press.
  const onChoose = (to: string, title: string, how?: { replace?: boolean }) =>
    how?.replace ? openHere(opensIn(cluster, to), title) : choose(opensIn(cluster, to), title);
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
    if ((topAt(p) || (thrownUp(speed) && !bar)) && endAt(p)) nearMove.fill({ opens: bare!, title: shown.title, id: shown.id });
    else if (bar) nearMove.pinTo({ opens: bare!, title: shown.title, pane: bar, id: shown.id });
    else if (end) return nearMove.set(end);
    else return;
    keptNow();
    deskPinned();
  };
  const inside = focused === holding;
  const focusIn = () => {
    nearHold(true);
    setFocused(holding);
  };
  return framed(
    <div
      ref={root}
      data-no-walk
      onPointerDownCapture={() => nearHold(true)}
      onFocusCapture={focusIn}
      onBlurCapture={(e) => !e.currentTarget.contains(e.relatedTarget) && setFocused('')}
      {...{ [WINDOW]: '', ...(nearKeys && { [FOCUSED]: '' }), ...(carried && { [CARRIED]: '' }) }}
      tabIndex={-1}
      className={`pointer-events-auto absolute z-40 flex flex-col overflow-hidden bg-bg outline-none border-border ${frame}`}
      // A layer of its own, as a floating window's (FloatWindow.tsx).
      style={{
        width: narrow ? undefined : nearBox.width,
        willChange: 'opacity',
        ...placed,
        transform: carried ? `translate(${shift.x}px, ${shift.y}px)` : undefined,
      }}
    >
      {/* Quieter till the focus is in it, the key's words over it not: they stand outside. */}
      <div
        className={`flex min-h-0 flex-1 flex-col bg-bg text-fg [&[data-mark]_textarea]:placeholder:text-transparent ${inside || narrow ? '' : 'unfocused'}`}
        {...(!inside && !narrow && { 'data-mark': '' })}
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
          <span className="truncate font-medium">{p?.name ?? (desk ? DESK_TITLE : shown.title)}</span>
          <span className="flex shrink-0 items-center gap-1 rounded-sm bg-surface px-1.5 py-0.5 text-xs text-muted">
            <Footprints size={12} />
            Nearby
          </span>
          <span className="flex-1" />
          <WindowNumber />
          <IconButton label="Pin" title={`Pin (${keyLabel(keysOf('town.pin')[0])})`} onClick={pinShown}>
            <Pin size={14} />
          </IconButton>
          <IconButton label="Close" onClick={() => setShut(near.key)}>
            <X size={14} />
          </IconButton>
        </div>
        {desk && <DeskRow />}
        <div className="@container relative flex min-h-0 flex-1">
          <PaneFocused.Provider value={nearKeys}>
            <PaneAgent.Provider value={agent}>
              <TabClose.Provider value={() => setShut(near.key)}>
                <TabBody
                  tab={tab}
                  cluster={cluster}
                  who={agentOf(bare!)}
                  onOpen={openFrom}
                  onChoose={onChoose}
                  onLeave={() => setShut(near.key)}
                />
              </TabClose.Provider>
            </PaneAgent.Provider>
          </PaneFocused.Provider>
        </div>
      </div>
      {!narrow && <TypeHint key={shown.id} root={root} inside={inside} />}
    </div>,
  );
}

const inRoom = (p: At, r: DOMRect) => p.x >= r.left && p.x <= r.right && p.y >= r.top && p.y <= r.bottom;
