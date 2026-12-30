import { X } from 'lucide-react-native';
import type { ReactNode } from 'react';
import { StyleSheet, View } from 'react-native';
import { RoundButton } from '#src/ui/Button.tsx';
import { Txt } from '#src/ui/Txt.tsx';

/** The top of a sheet: × left, its title in the middle, and what finishes it right; `closeRight`: × right, over a sheet finished below. */
export const SheetHead = ({ title, close, right, ground, closeRight }: Head) => {
  const x = <RoundButton label="Close" icon={X} size={44} ground={ground} onPress={close} />;
  return (
    <View style={s.head}>
      <View style={s.side}>{!closeRight && x}</View>
      <Txt kind="head" accessibilityRole="header">
        {title}
      </Txt>
      <View style={[s.side, s.right]}>{closeRight ? x : right}</View>
    </View>
  );
};
type Head = { title: string; close: () => void; right?: ReactNode; ground?: string; closeRight?: boolean };

const s = StyleSheet.create({
  head: { flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between', height: 72, paddingTop: 12 },
  side: { width: 76 },
  right: { alignItems: 'flex-end' },
});
