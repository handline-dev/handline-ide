// The page's one reader of the shell's navigate (navigate.ts says where each goes). A join link and a mode are taken at once; the rest wait
// until the app is up to open them, through goPage, goAgent and goAgents, so in Town mode they land in the town as any other going does.
// It also tells the shell the mode, for View's IDE and Town to check the one on.
import { useEffect } from 'react';
import { joinWithLink } from '#src/connection/join.tsx';
import { setAppMode, useAppMode } from '#src/layout/appMode.ts';
import { routeOf, type Route } from '#src/layout/navigate.ts';
import { goAgent, goAgents, goPage } from '#src/layout/openTab.tsx';
import { bridge } from '#src/layout/historyBridge.ts';
import { nav } from '#src/layout/nav.ts';
import { openTeamLink, useFirstRunOpen } from '#src/onboarding/data/firstRun.ts';
import { openSettings } from '#src/settings/open.ts';
import { shell } from '#src/shell.ts';

let up = false;
bridge(history, window, nav);
let waiting: Route[] = [];

function take(r: Route) {
  if (r.to === 'join') void joinWithLink(r.link);
  else if (r.to === 'team') openTeamLink({ id: r.id, name: r.name });
  else if (r.to === 'mode') setAppMode(r.mode);
  else if (!up) waiting.push(r);
  else if (r.to === 'settings') openSettings(r.section ? { section: r.section } : {});
  else go(r);
}

function go(r: Exclude<Route, { to: 'join' | 'team' | 'mode' | 'settings' }>) {
  if (r.to === 'agent') goAgent(r.key);
  else if (r.to === 'agents') goAgents();
  else goPage(r.opens, r.label);
}

/** Mounted once at the root, outside the app, so a join link works before the app is up. */
export function Navigations() {
  const mode = useAppMode();
  const unpicked = useFirstRunOpen();
  useEffect(() => void shell()?.appMode?.(unpicked ? null : mode), [mode, unpicked]);
  useEffect(
    () =>
      shell()?.onNavigate?.((to) => {
        const r = routeOf(to);
        if (r) take(r);
      }),
    [],
  );
  useEffect(() => {
    if (!shell()) return;
    // A mouse's back and forward buttons, which the browser handles itself but the app's window does not.
    const side = (e: MouseEvent) => {
      if (e.button !== 3 && e.button !== 4) return;
      e.preventDefault();
      if (e.button === 3) nav.back();
      else nav.forward();
    };
    window.addEventListener('mouseup', side);
    return () => window.removeEventListener('mouseup', side);
  }, []);
  return null;
}

/** Called by the app once it opens what is gone to; what came before is opened then. */
export function useNavigationsUp() {
  useEffect(() => {
    up = true;
    const now = waiting;
    waiting = [];
    now.forEach(take);
    return () => {
      up = false;
    };
  }, []);
}
