import { X } from 'lucide-react-native';
import type { ReactNode } from 'react';
import { StyleSheet, View } from 'react-native';
import { RoundButton } from '#src/ui/Button.tsx';
import { Txt } from '#src/ui/Txt.tsx';

/** The top of a sheet: × left, its title in the middle, and what finishes it right. */
export const SheetHead = ({ title, close, right, ground }: { title: string; close: () => void; right?: ReactNode; ground?: string }) => (
  <View style={s.head}>
    <View style={s.side}>
      <RoundButton label="Close" icon={X} size={44} ground={ground} onPress={close} />
    </View>
    <Txt kind="head" accessibilityRole="header">
      {title}
    </Txt>
    <View style={[s.side, s.right]}>{right}</View>
  </View>
);

const s = StyleSheet.create({
  head: { flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between', height: 72, paddingTop: 12 },
  side: { width: 76 },
  right: { alignItems: 'flex-end' },
});
