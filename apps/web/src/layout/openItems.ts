// What a right-click on anything that opens a tab offers, from what it opens. Pure.
import { splitSpace } from '#src/connection/clusters.tsx';
import { opened, ownedBy } from '#src/layout/kinds.tsx';
import { parseFileLink } from '#src/viewer/fileTarget.ts';
import { SHORTCUT } from '#src/layout/openTab.tsx';

export type OpenItem =
  | { id: 'tab' | 'builtin' | 'side' | 'below'; label: string; shortcut?: string }
  | { id: 'copy'; label: string; text: string; name: string }
  | { id: 'browser'; label: string; url: string };

/** The three ways to open, with their shortcuts, then a way to copy what it names (a task's T-number, a file's path). A web page
 * offers only the built-in browser, the external one and its link. */
export function openItems(opens: string): OpenItem[] {
  const url = opened(opens, 'web');
  if (url)
    return [
      { id: 'builtin', label: 'Open in built-in browser', shortcut: SHORTCUT.tab },
      { id: 'browser', label: 'Open in external browser', url },
      { id: 'copy', label: 'Copy link', text: url, name: 'the link' },
    ];
  const items: OpenItem[] = [
    { id: 'tab', label: 'Open in new tab', shortcut: SHORTCUT.tab },
    { id: 'side', label: 'Open to the side', shortcut: SHORTCUT.side },
    { id: 'below', label: 'Open below' },
  ];
  const task = opened(opens, 'task');
  if (task) items.push({ id: 'copy', label: `Copy T${task}`, text: `T${task}`, name: 'the task number' });
  const inner = splitSpace(opens).agent;
  const file = opened(ownedBy(inner)?.kind ?? inner, 'file');
  if (file) items.push({ id: 'copy', label: 'Copy path', text: parseFileLink(file).path, name: 'the path' });
  return items;
}
