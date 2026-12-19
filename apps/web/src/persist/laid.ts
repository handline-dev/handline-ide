// Each layout's saved trees, by who keeps it (the IDE, the town): a tab both show is one tab, kept while either has it
// (persist/tabState's sweepLaid). Imports nothing, so a layout registers as its module loads, whatever imports it first.
import type { Node } from '#src/layout/tree.ts';

const layouts = new Map<string, () => Node[]>();
export const laysTabs = (who: string, saved: () => Node[]) => void layouts.set(who, saved);
export const laidTrees = (): Node[] => [...layouts.values()].flatMap((saved) => saved());
