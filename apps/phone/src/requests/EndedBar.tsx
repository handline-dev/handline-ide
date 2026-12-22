// How a request ended, at the foot of its screen where its answers were.
import { Check, Minus, RotateCw, X, type LucideIcon } from 'lucide-react-native';
import { StyleSheet, View } from 'react-native';
import type { RunOutcome } from '@handline/app-core/shared';
import { NO_LONGER_WAITING } from '@handline/app-data';
import { useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

export const PROPOSAL_ICON: Record<RunOutcome['mark'], LucideIcon> = { ok: Check, fail: X, denied: X, running: RotateCw, other: Minus };

/** `ok`: it ended as asked, and its icon is green. */
export function EndedBar({ icon: Icon, said, ok = false }: { icon: LucideIcon; said: string; ok?: boolean }) {
  const theme = useTheme();
  return (
    <View style={s.bar} accessibilityLiveRegion="polite">
      <Icon size={20} color={ok ? theme.ok : theme.muted} />
      <Txt tone="muted" numberOfLines={3} style={s.said}>
        {said}
      </Txt>
    </View>
  );
}

/** Ended, and not by an answer this phone knows of. */
export const GoneBar = () => <EndedBar icon={Minus} said={NO_LONGER_WAITING} />;

const s = StyleSheet.create({
  // As high as the bar of buttons it takes the place of.
  bar: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'center',
    gap: 8,
    minHeight: 70,
    paddingHorizontal: 16,
    paddingVertical: 10,
  },
  said: { flexShrink: 1 },
});
