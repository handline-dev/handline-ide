// The swipe that puts a row of Requests off, or brings one back; `children` takes the long press's menu of times. Neither for a row
// that cannot be put off.
import { Clock, Undo2 } from 'lucide-react-native';
import type { ReactNode } from 'react';
import type { LaterAt } from '@handline/app-core/shared';
import type { RequestsViewRow } from '@handline/client';
import { ActionRow } from '#src/chat/SwipeRow.tsx';
import { laterKeyOf, pressUntil, showLaterMenu, usePutOff } from '#src/requests/later.ts';
import { useTheme } from '#src/ui/theme.ts';

export function LaterSwipe({ p, off, children }: { p?: RequestsViewRow; off?: LaterAt; children: (menu?: () => void) => ReactNode }) {
  const theme = useTheme();
  const put = usePutOff();
  const key = p ? laterKeyOf(p) : null;
  if (!key) return children();
  const body = children(() => showLaterMenu({ off: !!off, put: (until) => put([key], until) }));
  return off ? (
    <ActionRow word="Now" icon={Undo2} ground={theme.muted} onAct={() => put([key], new Date(0).toISOString())}>
      {body}
    </ActionRow>
  ) : (
    <ActionRow word="Later" icon={Clock} ground={theme.muted} onAct={() => put([key], pressUntil())}>
      {body}
    </ActionRow>
  );
}
