// The pages of Settings Back and Forward walk: its sections, and in them a workspace, an agent or a device. Over the whole app Settings
// walks them itself (layout/nav.ts), so what is behind it stays where it was; in a town window the town asks them before the window's
// tab (town/windowWalk.ts). Kept while Settings is open: Back stops at the page it opened on.
import { useContext, useEffect, useRef, useState } from 'react';
import { nav, type Walker } from '#src/layout/nav.ts';
import { PaneFocused } from '#src/layout/openTab.tsx';
import { canMove, move, push, start, type Steps } from '#src/layout/steps.ts';
import { read, write } from '#src/persist/kv.ts';
import { isSection, type Section, type SettingsTarget } from '#src/settings/open.ts';

/** One page of Settings; '' where it names none. `cluster`: whose settings. */
export type SettingsPlace = { section: Section; workspace: string; agent: string; device: string; cluster: string };

/** Where a link leads; what it leaves out is where the menu was last. */
function placeOf(to: SettingsTarget): SettingsPlace {
  const section = to.section ?? read<unknown>('settings:section', 'general');
  return {
    section: isSection(section) ? section : 'general',
    workspace: to.workspace ?? read('settings:workspace', ''),
    // The agent kept is one of the workspace kept.
    agent: to.agent ?? (to.workspace === undefined ? read('settings:agent', '') : ''),
    device: to.device ?? '',
    cluster: to.cluster ?? '',
  };
}

function keep(p: Partial<SettingsPlace>) {
  if (p.section !== undefined) write('settings:section', p.section);
  if (p.workspace !== undefined) write('settings:workspace', p.workspace);
  if (p.agent !== undefined) write('settings:agent', p.agent);
}

/** `opening` counts the links that led here: a new one is a step to `to`. */
export function useSettingsSteps({ to, opening, inWindow }: { to: SettingsTarget; opening: number; inWindow: boolean }) {
  const [first] = useState(() => placeOf(to));
  const [steps, setSteps] = useState<Steps<SettingsPlace>>(() => start(first));
  const [seen, setSeen] = useState(opening);
  if (seen !== opening) {
    setSeen(opening);
    const linked = placeOf(to);
    setSteps(push(steps, linked));
  }
  const latest = useRef(steps);
  useEffect(() => {
    latest.current = steps;
    nav.refresh();
  }, [steps]);
  const focused = useContext(PaneFocused);
  const walks = !inWindow || focused;
  useEffect(() => {
    if (!walks) return;
    const walker: Walker = {
      over: !inWindow,
      can: (by) => canMove(latest.current, by),
      go: (by) => {
        // Over the app a press at the end is taken all the same: passed on, the browser's Back would leave the page.
        if (!canMove(latest.current, by)) return !inWindow;
        const next = move(latest.current, by);
        latest.current = next;
        keep(next.list[next.at]);
        setSteps(next);
        return true;
      },
    };
    return inWindow ? nav.walkPage(walker) : nav.walk(walker);
  }, [walks, inWindow]);
  /** Goes to a page from where it is now, not where the caller was drawn; a device is left unless it is named. */
  const go = (next: Partial<SettingsPlace>) => {
    const now = latest.current;
    const after = push(now, { ...now.list[now.at], device: '', ...next });
    latest.current = after;
    keep(next);
    setSteps(after);
  };
  /** Back to the list from `device`'s page; nothing once another page shows (a removal that ends late). */
  const closeDevice = (device: string) => {
    const now = latest.current;
    if (now.list[now.at].device === device) go({ device: '' });
  };
  return { place: steps.list[steps.at], go, closeDevice };
}
