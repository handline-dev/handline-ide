import { InCluster, SpaceCluster, spaceOf, splitSpace, tabIn } from '#src/connection/clusters.tsx';
import { useTabKeys } from '#src/layout/tabKeys.ts';
import { useShortcut } from '#src/ui/shortcut.ts';
import { useFloor } from '#src/ui/layers.tsx';
import { useAgents, useNameOf, useTagOf, useWrite } from '@handline/app-data';
import { HelperTag } from '#src/ui/HelperTag.tsx';
import { PaneAgent, PaneFocused, PaneTakes, setShownWorkspace, TabClose, ShownTabs, type How, type Made } from '#src/layout/openTab.tsx';
import { useDropTarget } from '#src/ui/dropTarget.tsx';
import { useCallback, useContext, useEffect, useRef, useState, type DragEvent, type ReactNode } from 'react';
import { TabBody } from '#src/layout/TabBody.tsx';
import { newTabKinds } from '#src/layout/newTabKinds.ts';
import { agentKind, choices, iconOf, labelOf, ownedBy, sameNames, shellHandle, shellOf, withAgent } from '#src/layout/kinds.tsx';
import { canSplit, canStep, isOpen, panes, whereTo, withRoom, type Action, type Node, type Pane, type Target } from '#src/layout/tree.ts';
import { EmptyTab } from '#src/layout/EmptyTab.tsx';
import { isTabDrag, nearBar, readTabDrag, slotAt, startTabDrag, showSlot, DROP_AREA } from '#src/ui/dnd.tsx';
import { SplitButton, SplitView, gripIn } from '#src/layout/paneChrome.tsx';
import { dotOf } from '#src/layout/TabDot.tsx';
import { isWebTab, useWebTabCloses, useWebTabReveal } from '#src/layout/webTabsHere.tsx';
import { TabHold } from '#src/layout/TabHold.tsx';
import { useWebTitles, webLabel } from '#src/tools/webTitles.ts';
import { agentOf, askedIn, carryIn, isLiveTab } from '#src/layout/screenLayout.ts';
import { TabBar } from '#src/ui/Tabs.tsx';
import { previewLook } from '#src/layout/previewTab.tsx';
import { focusPane, landingOf, paneOf, type Landing } from '#src/layout/landFocus.ts';
import { PANE_BAR, PANE_BODY, PaneGrip, paneZone, showPaneZone, type GripProps } from '#src/layout/paneGrip.tsx';
import { fitsOnScreen, paneMin, useWindowMin } from '#src/layout/paneMin.ts';
import { useSize } from '#src/ui/useSize.ts';
import { askedOf, isTab } from '#src/layout/webFrom.ts';
import { toastFailed } from '#src/ui/toastFailed.ts';
import { KeyFoot, WindowNumber } from '#src/ui/KeyCap.tsx';
import { FOCUSED, WINDOW } from '#src/ui/windows.ts';
import { useInTown } from '#src/layout/appMode.ts';

export type Dispatch = (a: Action) => void;
/** What a tab bar's handle does, per pane; a place with its own (the town) gives it, else the whole tab bar moves within the layout. */
export type Grip = (pane: Pane) => Omit<GripProps, 'label'>;
/** A tab's icon in place of its kind's: the town shows a person's face on their chat. */
export type IconFor = (opens: string | undefined) => ReactNode | undefined;

/** Names as the agent's workspace reads them: its own agents by name alone, a seat with its number. */
const useNamesHere = (agent: string | null) => useTagOf(useAgents().data?.agents.find((a) => a.key === agent)?.workspace);

/** `agent`: the agent's key with its cluster (`@c/bob`), the one an agent's kind asked for bare is opened naming. */
type Context = { root: Node; agent: string | null; dispatch: Dispatch; nameOf: (key: string) => string; focus: (pane: string) => void };

/** Applies a drop of any tab source (a tab moving, or a thing to open) at `to`. Something already open
 * here is not opened twice: its tab comes up, and a toast says why. */
function dropTo(e: DragEvent, to: Target, { root, agent, dispatch, nameOf }: Context) {
  const drag = readTabDrag(e);
  if (!drag) return;
  e.preventDefault();
  if ('move' in drag) return dispatch({ type: 'move', from: drag.move.pane, tab: drag.move.tab, tabs: drag.move.tabs, to });
  const opens = carryIn(drag.open.opens, agent);
  // A link dragged out of a pane is opened from that pane's agent, not the one it is dropped by.
  const asked = drag.open.from === undefined ? askedIn(opens, agent) : { opens, from: drag.open.from };
  // A tab already open, pinned or not, moves to where it was dropped.
  for (const p of panes(root)) {
    const tab = p.tabs.find((t) => isTab(t, asked));
    if (tab) return dispatch({ type: 'move', from: p.id, tab: tab.id, to });
  }
  if (isOpen(root, asked)) return dispatch({ type: 'show', ...asked, title: labelOf(opens, nameOf) });
  dispatch({ type: 'open', ...asked, title: labelOf(opens, nameOf), to });
}

/** Opens `opens` from pane `from`, where `how` asks (whereTo). Something already open is brought up where it is, not opened twice.
 * An agent's kind asked for bare (the chat's Agent terminal button) is opened naming the agent it was asked from: a tab that named
 * none would draw with whichever agent the focused tab shows, and once it is the focused tab itself, with none, and go blank. */
export function openFrom(
  { root, agent, dispatch, nameOf, focus }: Context,
  { from, bare, how = 'here', made = {} }: { from: string; bare: string; how?: How; made?: Made },
) {
  const opens = carryIn(bare, agent);
  const title = labelOf(opens, nameOf);
  const { id, from: by } = made;
  const asked = id ? askedOf({ id, opens, from: by }) : by === undefined ? askedIn(opens, agent) : { opens, from: by };
  // Open already (and asked for here, or an agent's one screen): its pane takes the focus. Else beside or below opens a new pane there.
  const at =
    how === 'here' || how === 'tab' || ownedBy(opens)?.kind === 'screen'
      ? (panes(root).find((p) => p.tabs.some((t) => t.id === id)) ?? panes(root).find((p) => p.tabs.some((t) => isTab(t, asked))))
      : undefined;
  if (at) {
    dispatch({ type: 'show', ...asked, title, id });
    return focus(at.id);
  }
  // A plain click takes the shown tab there, as a browser's does, unless that tab or the target is live (isLiveTab) or pinned.
  const p = panes(root).find((x) => x.id === from);
  const shown = p?.tabs.find((t) => t.id === p.active);
  const replaceable = !!shown && shown.closable !== false && !isLiveTab(shown.opens) && !isLiveTab(opens);
  if (how === 'here' && !id && replaceable) {
    dispatch({ type: 'navigate', pane: from, ...asked, title });
    return focus(from);
  }
  dispatch({ type: 'open', ...asked, title, to: withRoom(whereTo(root, from, how), fitsOnScreen), ...(id ? { id } : {}) });
}

/** One pane: its tab bar (a drop there inserts at the line) and its body (a drop at an edge splits there,
 * in the middle merges). */
function PaneView({
  root,
  pane,
  agent,
  dispatch,
  focused,
  onFocus,
  lead,
  grip,
  iconFor,
  quiet,
}: {
  root: Node;
  pane: Pane;
  grip: Grip;
  iconFor?: IconFor;
  /** The agent the focused tab shows: the one a new tab's agent kind is for when this pane's own tab names none. */
  agent: string | null;
  dispatch: Dispatch;
  /** Whether this pane is the focused one: a thin accent outline marks it when there are several. */
  focused: boolean;
  onFocus: (pane: string) => void;
  lead?: ReactNode;
  /** The workspace takes no keys (Workspace's `quiet`): neither does what this pane shows. */
  quiet: boolean;
}) {
  const town = useInTown();
  const bar = useRef<HTMLDivElement>(null);
  const body = useRef<HTMLDivElement>(null);
  const section = useRef<HTMLElement>(null);
  const size = useSize(section, (el) => ({ w: el.offsetWidth, h: el.offsetHeight }), { w: Infinity, h: Infinity });
  const min = paneMin.useValue();
  const { tab: current, cluster: there } = tabIn(pane.tabs.find((t) => t.id === pane.active));
  // An agent's tab (its chat, terminal, changes) names it; another tab draws with the agent of the focused one.
  const who = agentOf(current?.opens) ?? agent;
  // `who` with its cluster: this tab's own when it names the agent, else the workspace's (the focused tab's).
  const workspaceCluster = useContext(SpaceCluster);
  const whoKey = who && spaceOf(agentOf(current?.opens) ? there : workspaceCluster, who);
  const nameOf = useNamesHere(who);
  const live = useWebTitles();
  const titles = sameNames(
    pane.tabs.map((t) => t.opens ?? ''),
    nameOf,
  ).map((title, i) => (isWebTab(pane.tabs[i].opens) ? webLabel(live[pane.tabs[i].id], pane.tabs[i].opens) : title));
  const closeShells = useCloseShells(who);
  const close = (ids: string[]) => {
    closeShells(pane.tabs.filter((t) => ids.includes(t.id)));
    ids.forEach((tab) => dispatch({ type: 'closeTab', pane: pane.id, tab }));
  };
  const openShell = useWrite('shell.open');
  /** Places what was picked, for the agent on screen; a new Terminal first opens its shell, so the tab is made with its handle. */
  const pick = (kind: string, place: (opens: string) => void) => {
    const named = (k: string) => (who && agentKind(k) ? withAgent(k, who) : k);
    if (kind !== 'newshell') return place(named(kind));
    // With an agent on screen, a shell in its worktree; with none, a plain one in the home folder.
    openShell
      .mutateAsync(who ? { agent: who } : {})
      .then((r) => {
        const shell = shellOf(r.terminal);
        place(named(shell));
      })
      .catch((e: unknown) => toastFailed('The terminal did not open', e));
  };
  const menu = newTabKinds({ kinds: choices, who, nameOf });
  // A tab, or a thing to open, dropped among the tabs or on the pane (its middle, or an edge to split there).
  const onBar = useDropTarget({
    accepts: isTabDrag,
    onOver: (e) => {
      if (!bar.current) return;
      onFocus(pane.id);
      showSlot(bar.current, slotAt(e, bar.current).x);
    },
    onDrop: (e) =>
      bar.current &&
      dropTo(e, { pane: pane.id, index: slotAt(e, bar.current).index }, { root, agent: whoKey, dispatch, nameOf, focus: onFocus }),
  });
  const landing = { pane: pane.id, widen: grip(pane).widen };
  const onBody = useDropTarget({
    accepts: isTabDrag,
    onOver: (e) => {
      if (!body.current) return;
      onFocus(pane.id); // the pane a tab is carried over is the one in focus
      if (bar.current && nearBar(e, body.current)) showSlot(bar.current, slotAt(e, bar.current).x);
      else showPaneZone(body.current, paneZone(e, body.current, landing), landing);
    },
    onDrop: (e) => {
      if (!body.current) return;
      if (bar.current && nearBar(e, body.current))
        return dropTo(e, { pane: pane.id, index: slotAt(e, bar.current).index }, { root, agent: whoKey, dispatch, nameOf, focus: onFocus });
      const z = paneZone(e, body.current, landing);
      dropTo(e, z === 'center' ? { pane: pane.id } : { pane: pane.id, edge: z }, { root, agent: whoKey, dispatch, nameOf, focus: onFocus });
    },
  });

  // Its tabs' keys act here, and holding Cmd shows them here.
  const keyed = !quiet && (focused || root.kind === 'pane');
  // The IDE's one pane needs no mark; the town's windows float beside another.
  const marked = keyed && (root.kind !== 'pane' || town);
  const addTab = (kind: string, how: How) =>
    pick(kind, (opens) => openFrom({ root, agent: whoKey, dispatch, nameOf, focus: onFocus }, { from: pane.id, bare: opens, how }));
  return (
    <section
      ref={section}
      data-pane={pane.id}
      {...{ [WINDOW]: '' }}
      {...(keyed && { [FOCUSED]: '' })}
      onPointerDownCapture={() => onFocus(pane.id)}
      onFocusCapture={() => onFocus(pane.id)}
      tabIndex={-1}
      className="relative flex min-h-0 min-w-0 flex-1 flex-col bg-bg text-fg outline-none"
    >
      {marked && <span aria-hidden className="pointer-events-none absolute inset-0 z-40 border border-accent" />}
      <div {...{ [PANE_BAR]: pane.id }} className="app-drag relative flex items-center border-b border-border bg-surface pr-2">
        <PaneGrip
          label={labelOf(current?.opens ?? '', nameOf) || 'Tab bar'}
          carries={{ pane: pane.id, tab: pane.active, tabs: pane.tabs.map((t) => t.id) }}
          {...grip(pane)}
        />
        {lead}
        <div ref={bar} className="relative min-w-0 flex-1 [&>[role=tablist]]:border-b-0" {...onBar.handlers}>
          <TabBar
            tabs={pane.tabs.map((t, i) => ({
              ...t,
              title: t.opens ? titles[i] : t.title,
              ...(joinedLabel(t.opens) ?? helperLabel(t.opens, t.opens ? titles[i] : t.title)),
              icon: iconFor?.(t.opens) ?? iconOf(t.opens),
              mark: <TabHold tab={t.id} opens={t.opens} agent={agent} />,
              dot: t.id === pane.active ? null : dotOf(t.opens, who),
              // The screen's last Empty tab is what closing leaves: it has no close to offer.
              closable: !(root.kind === 'pane' && pane.tabs.length === 1 && !t.opens),
              ...(t.preview && previewLook(t.title, () => dispatch({ type: 'keep', pane: pane.id, tab: t.id }))),
            }))}
            active={pane.active}
            onSelect={(tab) => dispatch({ type: 'select', pane: pane.id, tab })}
            onClose={(tab) => close([tab])}
            onCloseTabs={close}
            newTabKinds={menu}
            onAdd={addTab}
            onTabDragStart={(tab, tabs, e) => startTabDrag(e, { move: { pane: pane.id, tab, tabs } })}
          />
          <PaneFocused.Provider value={keyed} children={<KeyFoot className="absolute inset-y-0 right-0 bg-surface" />} />
        </div>
        <WindowNumber />
        {grip(pane).extra}
        {grip(pane).splits !== false && (
          <SplitButton
            fits={(edge) => canSplit(size, edge, min)}
            onSplit={(edge) => dispatch({ type: 'split', pane: pane.id, edge })}
            onClose={
              root.kind === 'split'
                ? () => {
                    closeShells(pane.tabs);
                    dispatch({ type: 'closePane', pane: pane.id });
                  }
                : undefined
            }
          />
        )}
      </div>
      <div ref={body} {...{ [PANE_BODY]: pane.id }} className="@container relative flex min-h-0 min-w-0 flex-1 bg-bg" {...onBody.handlers}>
        <PaneFocused.Provider value={keyed}>
          <PaneTakes.Provider value={() => onFocus(pane.id)}>
            <TabClose.Provider value={current ? () => close([current.id]) : undefined}>
              <PaneAgent.Provider value={whoKey}>
                <TabBody
                  tab={current}
                  cluster={there}
                  who={who}
                  onOpen={(opens, how, made) =>
                    openFrom({ root, agent: whoKey, dispatch, nameOf, focus: onFocus }, { from: pane.id, bare: opens, how, made })
                  }
                  onChoose={(opens, title) => current && dispatch({ type: 'choose', pane: pane.id, tab: current.id, opens, title })}
                  onLeave={() =>
                    current &&
                    (canStep(current, -1) ? dispatch({ type: 'step', pane: pane.id, tab: current.id, by: -1 }) : close([current.id]))
                  }
                />
              </PaneAgent.Provider>
            </TabClose.Provider>
          </PaneTakes.Provider>
        </PaneFocused.Provider>
        {current && !current.opens && (
          <EmptyTab
            items={menu}
            onPick={(kind) =>
              pick(kind, (opens) => dispatch({ type: 'choose', pane: pane.id, tab: current.id, opens, title: labelOf(opens) }))
            }
          />
        )}
      </div>
    </section>
  );
}

/** The view of the layout tree (src/layout/tree.ts); every change is an Action through its reducer.
 * `lead` goes at the start of the top-left pane's tab bar (the sidebar controls' room when it is closed). */
export function Workspace({
  root,
  agent,
  focus,
  onFocus,
  dispatch,
  reopenClosed,
  lead,
  quiet = false,
  grip,
  iconFor,
}: {
  root: Node;
  /** The agent the focused tab shows, or null. */
  agent: string | null;
  /** The focused pane: Cmd+W closes its tab, the sidebar opens into it. */
  focus: string;
  onFocus: (pane: string) => void;
  dispatch: Dispatch;
  /** Opens the last closed tab again; a tab whose pane is gone goes to this pane. */
  reopenClosed: (pane: string) => void;
  lead?: ReactNode;
  /** Takes no keys and is not where the sidebar opens: the town is on top, or another layout holds the focus. */
  quiet?: boolean;
  grip?: Grip;
  iconFor?: IconFor;
}) {
  const nameOf = useNamesHere(agent);
  // A tab moved or opened takes the keys where it lands, as a click there would.
  const [landed, setLanded] = useState<Landing | null>(null);
  const act: Dispatch = (a) => {
    setLanded(landingOf(a));
    dispatch(a);
  };
  // Each landing focuses once: a later layout change must not take the keys back from where the person put them.
  const used = useRef<Landing | null>(null);
  useEffect(() => {
    const id = landed && landed !== used.current && paneOf(root, landed);
    if (!id) return;
    used.current = landed;
    focusPane(id);
  }, [root, landed]);
  const gripOf = grip ?? gripIn(act);
  const area = useRef<HTMLDivElement>(null);
  useWindowMin(root, area, { on: !quiet && !grip });
  const render = (node: Node, { topLeft }: { topLeft: boolean }): ReactNode =>
    node.kind === 'pane' ? (
      <PaneView
        key={node.id}
        root={root}
        pane={node}
        agent={agent}
        dispatch={act}
        focused={node.id === focus}
        onFocus={onFocus}
        lead={topLeft ? lead : undefined}
        quiet={quiet}
        grip={gripOf}
        iconFor={iconFor}
      />
    ) : (
      <SplitView key={node.id} node={node} dispatch={dispatch}>
        {[render(node.a, { topLeft }), render(node.b, { topLeft: false })]}
      </SplitView>
    );
  const closeShells = useCloseShells(agent);
  useWebTabCloses(root, dispatch);
  useWebTabReveal(root, dispatch);
  // Cmd+W (Ctrl+W elsewhere) closes the tab on screen in the pane last used, Cmd+Shift+T opens the last closed again; the desktop
  // shell's menu items send the same keys. The tab keys move through its tabs (layout/tabKeys).
  useTabKeys(
    () => panes(root).find((x) => x.id === focus) ?? panes(root)[0],
    (pane, tab) => dispatch({ type: 'select', pane, tab }),
    !quiet,
  );
  // Cmd-W with nothing open over the page (ui/layers.tsx).
  useFloor(() => {
    const all = panes(root);
    const p = all.find((x) => x.id === focus) ?? all[0];
    closeShells(p.tabs.filter((t) => t.id === p.active));
    dispatch({ type: 'closeTab', pane: p.id, tab: p.active });
  }, !quiet);
  useShortcut('app.reopen', () => reopenClosed(focus), { on: !quiet });
  // A drag region takes no drop: while a tab is dragged it steps aside, so a drop on the tab bar's free space still lands.
  useEffect(() => {
    const on = () => (document.body.dataset.dragging = '');
    const off = () => delete document.body.dataset.dragging;
    addEventListener('dragstart', on, { capture: true });
    addEventListener('dragend', off, { capture: true });
    addEventListener('drop', off, { capture: true });
    return () => {
      removeEventListener('dragstart', on, { capture: true });
      removeEventListener('dragend', off, { capture: true });
      removeEventListener('drop', off, { capture: true });
    };
  }, []);
  // Opened from outside a pane (the sidebar): from the focused pane.
  const outer = useContext(ShownTabs); // a float window's cards also see the workspace under it
  const workspaceCluster = useContext(SpaceCluster);
  const agentKey = agent && spaceOf(workspaceCluster, agent);
  useEffect(() => {
    if (!quiet && !grip)
      setShownWorkspace((opens, how, made) =>
        openFrom({ root, agent: agentKey, dispatch, nameOf, focus: onFocus }, { from: focus, bare: opens, how, made }),
      );
  });
  return (
    <ShownTabs.Provider value={new Set([...outer, ...panes(root).flatMap((p) => p.tabs.find((t) => t.id === p.active)?.opens ?? [])])}>
      <div ref={area} {...{ [DROP_AREA]: '' }} className="flex min-h-0 min-w-0 flex-1">
        {render(root, { topLeft: true })}
      </div>
    </ShownTabs.Provider>
  );
}

/** Closes the shells of tabs being closed. */
function useCloseShells(agent: string | null) {
  const { mutate } = useWrite('shell.close', agent ?? undefined);
  return useCallback(
    (tabs: { opens?: string }[]) => {
      for (const t of tabs) {
        // Another agent's shell (`shell:<handle>|<agent>`) closes by its own handle.
        const opens = t.opens ?? '';
        const h = shellHandle(ownedBy(opens)?.kind ?? opens);
        if (h) mutate({ terminal: h });
      }
    },
    [mutate],
  );
}

/** A joined cluster's tab (`@<cluster>/<opens>`) is named with that cluster's agents, as the sidebar names them. */
function joinedLabel(opens: string | undefined) {
  const { cluster, agent: inner } = splitSpace(opens ?? '');
  if (!cluster) return null;
  return {
    label: (
      <InCluster id={cluster}>
        <JoinedTitle opens={inner} />
      </InCluster>
    ),
  };
}
/** A helper's chat tab: the Helper badge before its numbered name. */
function helperLabel(opens: string | undefined, title: string) {
  return opens?.startsWith('chat:') ? { label: <HelperTitle agent={opens.slice(5)} title={title} /> } : {};
}
function HelperTitle({ agent, title }: { agent: string; title: string }) {
  const helper = useTagOf()(agent) !== useNameOf()(agent);
  return (
    <>
      {helper && <HelperTag className="mr-1" />}
      {title}
    </>
  );
}
function JoinedTitle({ opens }: { opens: string }) {
  const nameOf = useTagOf();
  return <>{labelOf(opens, nameOf)}</>;
}
