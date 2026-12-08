// The nearby window: what the founder stopped beside (near.ts), as a panel with no tab bar floating in the free place (a sheet on a
// phone). It follows the founder and closes as it walks off; its pin makes it a tab in a window that stays. Enter while walking goes into
// its box, Esc there goes back to walking; Esc while walking, or ×, shuts it until the next stop.
import { chorded } from '@handline/app-core/shared';
import { Footprints, Pin, X } from 'lucide-react';
import { useEffect, useEffectEvent, useRef, useState } from 'react';
import { opensIn, tabIn, useCluster } from '#src/connection/clusters.tsx';
import { agentOf } from '#src/layout/screenLayout.ts';
import { labelOf } from '#src/layout/kinds.tsx';
import { TabBody } from '#src/layout/TabBody.tsx';
import { IconButton } from '#src/ui/IconButton.tsx';
import { useEscape } from '#src/ui/useEscape.ts';
import { Face } from '#src/town/face.tsx';
import { notMine, type Founder } from '#src/town/founder.tsx';
import { nearOf, type Near } from '#src/town/near.ts';
import { useTownShown } from '#src/town/Windows.tsx';

/** What the founder is beside, kept as it walks (`sought`: what a click sent it to); its person as `things` has it now. */
export function useNear(founder: Founder, things: Near[], sought: Sought | null): Near | null {
  const [near, setNear] = useState<Near | null>(null);
  const look = useEffectEvent(() =>
    setNear((was) => {
      const now = nearOf({ me: founder.get(), things, was, sought: sought?.key });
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
  // A click on another thing on the spot the founder already stands at moves nobody: look again.
  useEffect(() => {
    const again = requestAnimationFrame(look);
    return () => cancelAnimationFrame(again);
  }, [sought]);
  return near && (things.find((t) => t.key === near.key) ?? null);
}

/** The thing a click last sent the founder to (near.ts thingsOf's key), and which click that was. */
export type Sought = { key: string; click: number };

/** `rows`: each person's figure on the people sheet, for its face; `sought`: the thing a click last sent the founder to. */
export function NearWindow(props: { founder: Founder; things: Near[]; rows: ReadonlyMap<string, number>; sought: Sought | null }) {
  const { founder, things, rows, sought } = props;
  const { show, pin, shows, keeps, narrow, nearBox, nearUp } = useTownShown();
  const here = useCluster();
  const near = useNear(founder, things, sought);
  // Shut by Esc or ×: stays shut while the founder is beside the same thing, until it is clicked again.
  const [shut, setShut] = useState<string | null>(null);
  const [heard, setHeard] = useState(sought);
  if (heard !== sought) {
    setHeard(sought);
    setShut(null);
  } else if (shut && shut !== near?.key) setShut(null);
  const pinned = !!near && keeps(near.opens);
  // Beside something already in a tab bar, that tab comes up, unless it is up already.
  const bringUp = useEffectEvent((key: string) => {
    const n = things.find((t) => t.key === key);
    if (n && !shows(n.opens)) show(n.opens, n.title);
  });
  const key = pinned ? near.key : null;
  // A tab bar that held it closed beside it shuts the window too, so a Close does not bring it straight back.
  const [held, setHeld] = useState(key);
  if (held !== key) {
    setHeld(key);
    if (held && !key && held === near?.key) setShut(held);
  }
  useEffect(() => {
    if (key) bringUp(key);
  }, [key]);
  const open = !!near && !pinned && shut !== near.key;
  const root = useRef<HTMLDivElement>(null);
  // Last, as in a tab bar: a key the chat takes first (closing a list) does not shut the window.
  useEscape(() => near && setShut(near.key), { on: open });
  useEnterTypes(root, open);
  useEscapeWalks(root, open);
  const floats = open && !narrow;
  const report = useEffectEvent(nearUp);
  useEffect(() => {
    report(floats);
    return () => report(false);
  }, [floats]);
  if (!open) return null;
  const p = near.person;
  const row = p && rows.get(p.key);
  const { tab, cluster } = tabIn({ id: `near:${near.key}`, title: near.title, opens: opensIn(here, near.opens) });
  const box = narrow
    ? 'inset-x-0 bottom-0 h-1/2 border-t'
    : `rounded-md border shadow-xl ${nearBox.side === 'left' ? 'left-4' : 'right-4'} top-4 bottom-4`;
  return (
    <div
      ref={root}
      data-no-walk
      className={`pointer-events-auto absolute z-40 flex flex-col overflow-hidden border-border bg-bg ${box}`}
      style={narrow ? undefined : { width: nearBox.width }}
    >
      <div className="flex h-10 shrink-0 items-center gap-2 border-b border-border pr-1.5 pl-3 text-sm">
        {row !== undefined && <Face row={row} size={20} />}
        <span className="truncate font-medium">{p?.name ?? near.title}</span>
        <span className="flex shrink-0 items-center gap-1 rounded-sm bg-surface px-1.5 py-0.5 text-xs text-muted">
          <Footprints size={12} />
          Nearby
        </span>
        <span className="flex-1" />
        <IconButton label="Pin" onClick={() => pin(near.opens, near.title, nearBox.side)}>
          <Pin size={14} />
        </IconButton>
        <IconButton label="Close" onClick={() => setShut(near.key)}>
          <X size={14} />
        </IconButton>
      </div>
      <div className="@container relative flex min-h-0 flex-1">
        <TabBody
          tab={tab}
          cluster={cluster}
          who={agentOf(near.opens)}
          onOpen={(opens) => show(opens, labelOf(opens))}
          onChoose={(opens, title) => show(opens, title)}
        />
      </div>
    </div>
  );
}

/** What Enter presses on its own, and so keeps. */
const PRESSABLE = 'button, a, [role="button"], [role="tab"], [tabindex]:not([tabindex="-1"])';

/** While `on`, Enter pressed while walking (on nothing that takes it) puts the caret in the box of the window in `root`. */
function useEnterTypes(root: React.RefObject<HTMLDivElement | null>, on: boolean) {
  useEffect(() => {
    if (!on) return;
    const down = (e: KeyboardEvent) => {
      const plain = e.key === 'Enter' && !e.isComposing && !e.shiftKey && !chorded(e);
      if (!plain || notMine(e.target)) return;
      if (e.target instanceof Element && e.target.closest(PRESSABLE)) return;
      const box = root.current?.querySelector<HTMLTextAreaElement>('textarea:not([disabled])');
      if (!box) return;
      e.preventDefault();
      box.focus();
    };
    window.addEventListener('keydown', down);
    return () => window.removeEventListener('keydown', down);
  }, [root, on]);
}

/** While `on`, Esc in the box of the window in `root` gives the keys back to walking, before the box hears it: here it never stops the
 *  agent at work (its stop button does) or shuts the window. */
function useEscapeWalks(root: React.RefObject<HTMLDivElement | null>, on: boolean) {
  useEffect(() => {
    const el = root.current;
    if (!on || !el) return;
    const down = (e: KeyboardEvent) => {
      if (e.key !== 'Escape' || e.isComposing || !(e.target instanceof HTMLTextAreaElement)) return;
      e.preventDefault();
      e.stopPropagation();
      e.target.blur();
    };
    el.addEventListener('keydown', down, { capture: true });
    return () => el.removeEventListener('keydown', down, { capture: true });
  }, [root, on]);
}
