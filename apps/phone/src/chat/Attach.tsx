// The small sheet + opens: Camera, Photos, Files.
import { useNavigation, type StaticScreenProps } from '@react-navigation/native';
import type { NativeStackNavigationProp } from '@react-navigation/native-stack';
import { Camera, File, Images, type LucideIcon } from 'lucide-react-native';
import { Pressable, StyleSheet, View } from 'react-native';
import type { Screens } from '#src/shell/nav.ts';
import { pickInto, type Way } from '#src/chat/pictures.ts';
import { SIDE, useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

const WAYS: { way: Way; label: string; icon: LucideIcon }[] = [
  { way: 'camera', label: 'Camera', icon: Camera },
  { way: 'photos', label: 'Photos', icon: Images },
  { way: 'files', label: 'Files', icon: File },
];

export function Attach({ route }: StaticScreenProps<{ box: string }>) {
  const nav = useNavigation<NativeStackNavigationProp<Screens>>();
  const theme = useTheme();
  const choose = (way: Way) => {
    // The sheet is still leaving for a moment: iOS shows one thing at a time.
    setTimeout(() => pickInto(route.params.box, way), 450);
    nav.goBack();
  };
  return (
    <View style={s.sheet}>
      {WAYS.map(({ way, label, icon: Icon }) => (
        <Pressable
          key={way}
          accessibilityRole="button"
          onPress={() => choose(way)}
          style={({ pressed }) => [s.tile, { backgroundColor: pressed ? theme.press : theme.raised }]}
        >
          <Icon size={26} color={theme.ink} />
          <Txt>{label}</Txt>
        </Pressable>
      ))}
    </View>
  );
}

const s = StyleSheet.create({
  sheet: { flexDirection: 'row', gap: 10, paddingHorizontal: SIDE, paddingTop: 28 },
  tile: { flex: 1, alignItems: 'center', justifyContent: 'center', gap: 8, height: 86, borderRadius: 14 },
});
