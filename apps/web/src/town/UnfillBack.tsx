// An office's way back to the town also gives a full window's room back: the Town of its breadcrumb leaves the full window and goes to the town.
import type { ReactNode } from 'react';
import { useTownShown } from '#src/town/Windows.tsx';

export function UnfillBack({ back, children }: { back: () => void; children: (back: () => void) => ReactNode }) {
  const { nearMove } = useTownShown();
  return children(() => {
    nearMove.unfill();
    back();
  });
}
