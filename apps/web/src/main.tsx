import { NewMacAsk } from '#src/connection/NewMacAsk.tsx';
import { ShareAsk } from '#src/connection/ShareAsk.tsx';
import { OlderBuild } from '#src/connection/OlderBuild.tsx';
import { useWindowKeys } from '#src/ui/windows.ts';
import { useShortcut } from '#src/ui/shortcut.ts';
import { useLayer } from '#src/ui/layers.tsx';
import { setAgentGo, setAgentsGo, setPageGo } from '#src/layout/openTab.tsx';
import { AnimatePresence, motion } from 'framer-motion';
import { useEffect, useRef, useState } from 'react';
import { createRoot } from 'react-dom/client';
import { Connect } from '#src/connection/Connect.tsx';
import { TabId } from '#src/persist/tabState.ts';
import { InCluster, SpaceCluster, splitSpace, useJoined, useJoinedReady } from '#src/connection/clusters.tsx';
import { TellOffice } from '#src/connection/TellOffice.tsx';
import { Boundary, brokenView } from '#src/ui/Boundary.tsx';
import { Gallery } from '#src/Gallery.tsx';
import { WebPages } from '#src/tools/webPages.tsx';
import { InstallPoll } from '#src/install/install.tsx';
import { instant, spring } from '#src/motion.ts';
import { Sidebar, SidebarControls, sidebarWidth } from '#src/Sidebar.tsx';
import { ModalHost } from '#src/ui/modal.tsx';
import { ConfirmAtHost } from '#src/ui/confirmAt.tsx';
import { SignInHost } from '#src/settings/data/sharedSignIn.tsx';
import { Navigations, useNavigationsUp } from '#src/layout/Navigations.tsx';
import { ZoneHighlight } from '#src/ui/dnd.tsx';
import { OpenMenuHost } from '#src/layout/openable.tsx';
import { StoreToasts, ToastHost, ToastNames } from '#src/ui/toast.tsx';
import { Splitter } from '#src/ui/Splitter.tsx';
import { officeOf, useScreenLayout } from '#src/layout/screenLayout.ts';
import { useIdeCarry } from '#src/layout/carry.ts';
import { goneTabs, leftKeys } from '#src/layout/goneTabs.ts';
import { Workspace } from '#src/Workspace.tsx';
import { TownMode } from '#src/town/mode.tsx';
import { inTown, useInTown } from '#src/layout/appMode.ts';
import { isExtraWindow, useWindowTabs, WindowMoves } from '#src/layout/windows.tsx';
import { StatusRow } from '#src/sidebar/StatusRow.tsx';
import { useAgentMoveWatch } from '#src/settings/AgentMoveWatch.tsx';
import { RequestsAcross } from '#src/requests/shared.tsx';
import { Onboarding } from '#src/onboarding/Onboarding.tsx';
import { Settings } from '#src/settings/Settings.tsx';
import { openSettings } from '#src/settings/open.ts';
import { PaletteHost } from '#src/palette/Palette.tsx';
import { noteRecent } from '#src/palette/store.ts';
import '#src/styles.css';
import '#src/theme.ts';
import { trackShellInsets } from '#src/shellInsets.ts';
import { MainSkeleton } from '#src/ui/AppSkeleton.tsx';
import { installDragSlop } from '#src/ui/dragSlop.ts';
import { ShellNotes } from '#src/connection/ShellNotes.tsx';
import { givePort, useDirectory, useDirectoryReady } from '@handline/app-data';
import { webPort } from '#src/port.ts';

function useNarrow(onWide: () => void) {
  const [narrow, setNarrow] = useState(() => window.innerWidth < 720);
  useEffect(() => {
    const on = () => {
      const now = window.innerWidth < 720;
      setNarrow(now);
      if (!now) onWide();
    };
    window.addEventListener('resize', on);
    return () => window.removeEventListener('resize', on);
  }, [onWide]);
  return narrow;
}

const clampWidth = (px: number) => Math.min(sidebarWidth.max, Math.max(sidebarWidth.min, px));

function App() {
  useAgentMoveWatch();
  // An extra window holds only moved tabs: no sidebar, no town, no status bar.
  const extra = isExtraWindow();
  // Under 720 px the sidebar hides by itself and opens over the content; the wide-window choice is kept apart.
  const [peek, setPeek] = useState(false);
  const narrow = useNarrow(() => setPeek(false));
  const [wideOpen, setWideOpen] = useState(true);
  const sidebar = narrow ? peek : wideOpen;
  const setOpen = (next: boolean | ((o: boolean) => boolean)) => (narrow ? setPeek : setWideOpen)(next);
  const open = sidebar && !extra;
  const pushed = open && !narrow;
  // The sidebar opened over a narrow window is a layer: Esc and the outside click close it.
  useLayer({ on: narrow && peek, close: () => setPeek(false) });
  // In Town mode the town covers the app with tab bars of its own, which then take the keys.
  const town = useInTown() && !extra;
  const [width, setWidth] = useState(sidebarWidth.initial);
  const [dragging, setDragging] = useState(false);
  const { shown, agent, page, onScreen, layout, focus, setFocus, select, selectPage, dispatch, reopenClosed } = useScreenLayout();
  useIdeCarry({ layout, focus, town });
  useWindowTabs(layout, dispatch);
  // What the focused tab shows is what the palette offers again, newest first.
  useEffect(() => noteRecent(shown), [shown]);
  const root = useRef<HTMLDivElement>(null);
  // Until the lists every name is read through arrive, bars stand where names will be: never a raw key.
  const ready = useDirectoryReady();
  // A deleted agent's or workspace's tabs close, as its row leaves the sidebar.
  const directory = useDirectory();
  const listed = useRef<Set<string> | null>(null);
  useEffect(() => {
    if (!ready) return;
    const now = new Set([...directory.agents.map((a) => a.key), ...directory.workspaces.map((w) => w.key)]);
    const tabs = goneTabs(layout, leftKeys(listed.current, now));
    listed.current = now;
    if (tabs.length) dispatch({ type: 'drop', tabs });
  }, [ready, directory, layout, dispatch]);
  // A joined cluster's agent opens in its own cluster.
  const here = splitSpace(agent ?? '');
  // A cluster left while one of its agents was on screen: Requests instead.
  const joined = useJoined();
  const joinedKnown = useJoinedReady();
  const gone = joinedKnown && !!here.cluster && !joined.some((j) => j.id === here.cluster);
  useEffect(() => {
    if (gone) selectPage('requests', 'Requests');
  }, [gone, selectPage]);
  // Settings covers the app instead of taking a tab.
  const goPage = (kind: string, title: string) => (kind === 'preferences' ? openSettings() : selectPage(kind, title));
  const afterPick = () => narrow && setPeek(false);
  const pickPage = (kind: string, title: string) => {
    goPage(kind, title);
    afterPick();
  };
  const pickAgent = (...args: Parameters<typeof select>) => {
    select(...args);
    afterPick();
  };
  setPageGo(goPage);
  setAgentGo(select);
  // The menu, the tray and a clicked notice open what they name once the app (and the town, a child of it) is up.
  useNavigationsUp();
  setAgentsGo(() => setOpen(true));
  const toggle = () => setOpen((o) => !o);
  // Cmd+B (Ctrl+B off a Mac) toggles the sidebar; captured so a terminal does not take it, but left to the editor's bold. The town has
  // no sidebar.
  useWindowKeys();
  useShortcut('app.sidebar', () => setOpen((o) => !o), {
    capture: true,
    overCover: true,
    when: (e) => !inTown() && !(e.target instanceof Element && e.target.closest('.cm-editor')),
  });

  return (
    <RequestsAcross>
      {/* In Town, the town tells the office it is in. */}
      {!town && <TellOffice shown={officeOf(shown)} />}
      <div className="flex h-full flex-col">
        {/* The content area: every layer that covers the app (Town, Settings) is inside it and clipped by it, so none can reach the
            status bar below, whatever the compositor does with it. It clips rather than hides, so a focus or a scrollIntoView
            inside can never scroll the whole area up under the title bar. */}
        <div className="relative min-h-0 flex-1 overflow-clip" style={{ contain: 'paint' }}>
          {/* Under the town while it shows: out of Tab's way, so the keys go through the town's own things, and not drawn: the town
            gets the graphics memory, and a piece of the town the page could not keep drawn shows nothing of the IDE through it. */}
          <div ref={root} inert={town} className={`relative flex h-full ${town ? 'invisible' : ''}`}>
            {narrow && open && <div className="fixed inset-0 z-30" onMouseDown={() => setPeek(false)} />}
            <motion.div
              initial={false}
              animate={{ width: open ? width : 0 }}
              transition={dragging ? instant : spring}
              className={`flex flex-col overflow-hidden bg-surface ${narrow ? 'absolute inset-y-0 left-0 z-30 border-r border-border' : 'shrink-0'}`}
            >
              <div className="app-drag shrink-0" style={{ height: 'max(40px, calc(var(--controls-top, 6px) + 34px))' }} />
              {!extra && (
                <Sidebar
                  width={width}
                  ready={ready}
                  onScreen={onScreen}
                  here={agent ?? page ?? undefined}
                  onSelectPage={pickPage}
                  onSelectAgent={pickAgent}
                />
              )}
            </motion.div>
            {pushed && (
              <Splitter
                axis="x"
                container={root}
                percent={((width - sidebarWidth.min) / (sidebarWidth.max - sidebarWidth.min)) * 100}
                onMove={(o) => setWidth(clampWidth(o))}
                onStep={(d) => setWidth((w) => clampWidth(w + d * 16))}
                onDragging={setDragging}
                label="Resize sidebar"
              />
            )}
            {ready ? (
              <InCluster key={here.cluster} id={here.cluster}>
                <SpaceCluster.Provider value={here.cluster}>
                  <WindowMoves.Provider value>
                    <Workspace
                      root={layout}
                      agent={agent === null ? null : here.agent}
                      focus={focus}
                      onFocus={setFocus}
                      dispatch={dispatch}
                      reopenClosed={reopenClosed}
                      quiet={town}
                      lead={
                        extra ? (
                          <div className="shrink-0" style={{ width: 'calc(8px + var(--lights-w, 0px))' }} />
                        ) : (
                          <AnimatePresence initial={false}>
                            {!pushed && !extra && (
                              <motion.div
                                key="lead"
                                initial={{ width: 0 }}
                                animate={{ width: 'auto' }}
                                exit={{ width: 0 }}
                                transition={spring}
                                className="shrink-0"
                              >
                                <div style={{ width: 'calc(104px + var(--lights-w, 0px))' }} />
                              </motion.div>
                            )}
                          </AnimatePresence>
                        )
                      }
                    />
                  </WindowMoves.Provider>
                </SpaceCluster.Provider>
              </InCluster>
            ) : (
              <MainSkeleton />
            )}
          </div>
          {/* Settings after the town, which it covers when opened from there (the bottom bar, a person's card). */}
          <TabId.Provider value="town">{!extra && <TownMode />}</TabId.Provider>
          <TabId.Provider value="settings">
            <Settings />
          </TabId.Provider>
        </div>
        {!extra && <StatusRow />}
      </div>
      <PaletteHost />
      {/* Fixed top-left; right of the Mac window buttons in the shell (shellInsets.ts). Last in the page: the shell
          takes the last region drawn where drag strips and this overlap. */}
      <div
        inert={town}
        className={`app-no-drag fixed z-30 ${town ? 'invisible' : ''}`}
        style={{ top: 'var(--controls-top, 6px)', left: 'calc(8px + var(--lights-w, 0px))' }}
      >
        {!extra && <SidebarControls onToggle={toggle} />}
      </div>
    </RequestsAcross>
  );
}

// Files dropped where nothing takes them are dropped, not opened in place of the app.
for (const type of ['dragover', 'drop'] as const)
  window.addEventListener(type, (e) => e.dataTransfer?.types.includes('Files') && e.preventDefault());

givePort(webPort);
installDragSlop();
trackShellInsets();
createRoot(document.getElementById('root')!).render(
  location.pathname === '/gallery' ? (
    <>
      <Gallery />
      <ModalHost />
      <ConfirmAtHost />
      <ToastHost />
    </>
  ) : (
    <>
      <Connect>
        <SignInHost>
          <Boundary loading={null} failed={brokenView('Handline')}>
            <App />
            <WebPages />
            <InstallPoll />
            <Onboarding />
          </Boundary>
          <OpenMenuHost />
          <ZoneHighlight />
          <Navigations />
          <ModalHost />
          <NewMacAsk />
          <ShareAsk />
          <ConfirmAtHost />
          <StoreToasts />
          <ToastNames />
          <OlderBuild />
        </SignInHost>
      </Connect>
      <ShellNotes />
      <ToastHost />
    </>
  ),
);
