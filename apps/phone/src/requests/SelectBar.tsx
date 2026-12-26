// The bar that appears while requests are picked: how many, and what pressing does to them (In progress are discarded, Your turn put off for Later, Done marked read).
import { Check, Clock, Trash2 } from 'lucide-react-native';
import { StyleSheet, View } from 'react-native';
import { Button } from '#src/ui/Button.tsx';
import { Txt } from '#src/ui/Txt.tsx';
import { useTheme } from '#src/ui/theme.ts';

export function SelectBar({
  count,
  discard,
  markRead,
  later,
}: {
  count: number;
  discard?: { n: number; run: () => void };
  markRead?: { n: number; run: () => void };
  later?: { n: number; run: () => void };
}) {
  const theme = useTheme();
  return (
    <View style={[s.bar, { backgroundColor: theme.bg, borderColor: theme.line }]}>
      <Txt tone="muted" style={s.said}>{`${count} selected`}</Txt>
      {discard && <Button label="Discard" icon={Trash2} tone="danger" onPress={discard.run} style={s.act} />}
      {later && <Button label="Later" icon={Clock} tone="primary" onPress={later.run} style={s.act} />}
      {markRead && <Button label="Mark read" icon={Check} tone="primary" onPress={markRead.run} style={s.act} />}
    </View>
  );
}

const s = StyleSheet.create({
  bar: {
    position: 'absolute',
    left: 0,
    right: 0,
    bottom: 0,
    flexDirection: 'row',
    alignItems: 'center',
    gap: 10,
    paddingHorizontal: 16,
    paddingVertical: 10,
    borderTopWidth: StyleSheet.hairlineWidth,
  },
  said: { flex: 1 },
  act: { minWidth: 120 },
});
