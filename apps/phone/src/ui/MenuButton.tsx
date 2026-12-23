// A round nav-bar button that opens the iOS menu of `actions`; `onPick` gets the id of the one chosen.
import { MenuView } from '@expo/ui/community/menu';
import type { MenuAction } from '@expo/ui/community/menu';
import type { LucideIcon } from 'lucide-react-native';
import { StyleSheet, View } from 'react-native';
import { RoundButton } from '#src/ui/Button.tsx';

export function MenuButton({
  label,
  icon,
  actions,
  onPick,
}: {
  label: string;
  icon: LucideIcon;
  actions: MenuAction[];
  onPick: (id: string) => void;
}) {
  return (
    <MenuView style={s.menu} actions={actions} onPressAction={({ nativeEvent }) => onPick(nativeEvent.event)}>
      <View pointerEvents="none">
        <RoundButton label={label} icon={icon} size={36} onPress={() => undefined} />
      </View>
    </MenuView>
  );
}

const s = StyleSheet.create({ menu: { width: 36, height: 36 } });
