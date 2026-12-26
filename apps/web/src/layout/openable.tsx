// The one way anything opens a tab: clicks and keys by howOf, a drag onto a tab bar or pane, and a right-click menu (openItems).
// Every element that opens a tab takes its props from useOpenable, so a new one gets all of it.
import { useOpensHere } from '#src/connection/clusters.tsx';
import { Menu as M } from '@base-ui/react/menu';
import { Copy, ExternalLink, Globe, PanelBottom, PanelRight, SquareArrowOutUpRight } from 'lucide-react';
import { useContext, useEffect, useState, type DragEvent, type KeyboardEvent, type MouseEvent, type ReactNode } from 'react';
import { FilesOf, howOf, PaneAgent, useOpenTab, type Gesture } from '#src/layout/openTab.tsx';
import { askedIn } from '#src/layout/screenLayout.ts';
import { carry, opened } from '#src/layout/kinds.tsx';
import { openItems, type OpenItem } from '#src/layout/openItems.ts';
import { copy } from '#src/ui/copy.ts';
import { startTabDrag } from '#src/ui/dnd.tsx';
import { MenuItem } from '#src/ui/Menu.tsx';
import { floatingSurface } from '#src/ui/Popover.tsx';

type Options = {
  /** Runs before an open by click, key or menu; not on a drag, which may come to nothing. */
  onOpen?: (how: Gesture) => void;
  /** Says what the tab shows once open, a file or an account; runs before every open, a drag's as it starts. */
  focus?: () => void;
  /** In place of a plain open: the sidebar shows an agent's workspace; a row that opens no tab opens what it is about. */
  here?: () => void;
  /** The agent the page is opened from, when that is not the one shown where it opens (a loopback link its agent wrote). */
  from?: string;
  /** False for an element with its own right-click menu, which puts <OpenItems> at its top instead: never two menus. */
  menu?: boolean;
};

/** Opens `opens` the app's way, with the options' extras. */
function useGo(opens: string | null, { onOpen, focus, here, from }: Options) {
  const openTab = useOpenTab();
  return (how: Gesture) => {
    focus?.();
    onOpen?.(how);
    if (here && (how === 'here' || !opens)) here();
    else if (opens && from === undefined) openTab(opens, how);
    else if (opens) openTab(opens, how, { from });
  };
}

/** Opens `opens` in a new tab, for a button that does only that (a Requests row's new-tab icon). */
export function useNewTab(opens: string | null, options: Options = {}) {
  const here = useOpensHere(opens);
  const go = useGo(here, options);
  return () => go('tab');
}

/** The props that make an element open `opens` (null: it opens no tab, only `here`). Plain Enter on a button or a link with an href
 * is left to its own click, so it does not open twice. */
export function useOpenable(what: string | null, options: Options = {}) {
  const files = useContext(FilesOf);
  const opens = useOpensHere(what && opened(what, 'file') ? carry(what, files) : what);
  const go = useGo(opens, options);
  const agent = useContext(PaneAgent);
  return {
    onClick: (e: MouseEvent) => go(howOf(e)),
    onAuxClick: (e: MouseEvent) => {
      if (e.button !== 1) return;
      e.preventDefault();
      go('tab');
    },
    onKeyDown: (e: KeyboardEvent) => {
      if (e.key !== 'Enter') return;
      const how = howOf(e);
      if (how === 'here' && clicksOnEnter(e.currentTarget)) return;
      e.preventDefault();
      go(how);
    },
    ...(opens && {
      draggable: true,
      onDragStart: (e: DragEvent) => {
        options.focus?.();
        startTabDrag(e, { open: { ...(agent === undefined ? { opens } : askedIn(opens, agent)), title: '' } });
      },
    }),
    ...(opens &&
      options.menu !== false && {
        onContextMenu: (e: MouseEvent) => {
          if (!showMenu) return; // no host (the gallery): the browser's own menu
          e.preventDefault();
          e.stopPropagation();
          showMenu({ x: e.clientX, y: e.clientY, items: openItems(opens), run: (item) => runItem(item, go) });
        },
      }),
  };
}

const clicksOnEnter = (el: Element) => el instanceof HTMLButtonElement || (el instanceof HTMLAnchorElement && !!el.href);

function runItem(item: OpenItem, go: (how: Gesture) => void) {
  if (item.id === 'copy') void copy(item.text, item.name, { say: true });
  else if (item.id === 'browser') window.open(item.url, '_blank', 'noopener,noreferrer');
  else go(item.id === 'builtin' ? 'tab' : item.id);
}

const ICON: Record<OpenItem['id'], ReactNode> = {
  tab: <SquareArrowOutUpRight size={14} />,
  builtin: <Globe size={14} />,
  side: <PanelRight size={14} />,
  below: <PanelBottom size={14} />,
  copy: <Copy size={14} />,
  browser: <ExternalLink size={14} />,
};

function Items({ items, run }: { items: OpenItem[]; run: (item: OpenItem) => void }) {
  return items.map((item) => (
    <MenuItem
      key={`${item.id}:${item.label}`}
      icon={ICON[item.id]}
      end={'shortcut' in item ? item.shortcut : undefined}
      onClick={() => run(item)}
    >
      {item.label}
    </MenuItem>
  ));
}

/** The open items at the top of an element's own right-click menu (a sidebar agent, a Requests row). */
export function OpenItems({ opens: what, ...options }: { opens: string } & Options) {
  const opens = useOpensHere(what);
  const go = useGo(opens, options);
  return <Items items={openItems(opens)} run={(item) => runItem(item, go)} />;
}

type Shown = { x: number; y: number; items: OpenItem[]; run: (item: OpenItem) => void };
let showMenu: ((s: Shown) => void) | null = null;

/** The right-click menu of every openable, mounted once at the app's root and opened at the pointer. */
export function OpenMenuHost() {
  const [open, setOpen] = useState(false);
  // Kept after closing, so the menu does not empty while it fades out.
  const [shown, setShown] = useState<Shown | null>(null);
  useEffect(() => {
    showMenu = (s) => {
      setShown(s);
      setOpen(true);
    };
    return () => {
      showMenu = null;
    };
  }, []);
  const anchor = shown && { getBoundingClientRect: () => DOMRect.fromRect({ x: shown.x, y: shown.y, width: 0, height: 0 }) };
  return (
    <M.Root open={open} onOpenChange={setOpen}>
      <M.Portal>
        {/* Offset from the pointer, so the release of a right-click does not land on Open. */}
        <M.Positioner anchor={anchor} side="bottom" align="start" sideOffset={2} alignOffset={2} collisionPadding={8} className="z-50">
          <M.Popup className={`${floatingSurface} min-w-40 p-1`}>{shown && <Items items={shown.items} run={shown.run} />}</M.Popup>
        </M.Positioner>
      </M.Portal>
    </M.Root>
  );
}
