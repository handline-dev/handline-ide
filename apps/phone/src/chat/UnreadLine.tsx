import { StyleSheet, View } from 'react-native';
import { useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

/** The line across the chat where what the person has not read starts: a hairline each side of its label. */
export function UnreadLine() {
  const theme = useTheme();
  return (
    <View style={s.line}>
      <View style={[s.rule, { backgroundColor: theme.accent }]} />
      <Txt kind="meta" tone="accent" bold>
        Unread from here
      </Txt>
      <View style={[s.rule, { backgroundColor: theme.accent }]} />
    </View>
  );
}

const s = StyleSheet.create({
  line: { alignItems: 'center', flexDirection: 'row', gap: 12, paddingBottom: 6, paddingHorizontal: 16, paddingTop: 10 },
  rule: { flex: 1, height: StyleSheet.hairlineWidth },
});
