// The town's windows as kept (Town.tsx): their tabs count as laid out while the town is not up, so a web page the IDE and the town
// share as one tab stays open on either side.
import { read } from '#src/persist/kv.ts';
import { laysTabs } from '#src/persist/laid.ts';
import type { Windows } from '#src/town/windows.ts';

export const PLACES = 'town-places';

laysTabs('town', () => {
  const w = read<Windows | null>(PLACES, null);
  return [w?.left?.root, w?.right?.root].flatMap((root) => root ?? []);
});
