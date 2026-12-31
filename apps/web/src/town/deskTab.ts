// The tab the founder's desk shows its chosen page as in the nearby window: its row (DeskRow.tsx) stands over it while it is one.
import type { Tab } from '#src/layout/tree.ts';

/** What the desk's nearby window is called, over the float and on its preview tab alike. */
export const DESK_TITLE = 'Your desk';
export const deskTabId = (id: string) => `desk:${id}`;
export const isDeskId = (id: string) => id.startsWith('desk:');
/** Whether `tab` is the desk's page standing in a tab bar, not kept there: the row is over it. */
export const isDeskPreview = (tab: Tab | undefined) => !!tab?.preview && isDeskId(tab.id);
