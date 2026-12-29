import { useNavigation } from '@react-navigation/native';
import { User } from 'lucide-react-native';
import { StyleSheet, View } from 'react-native';
import { useMe } from '@handline/app-react';
import { BarButton } from '#src/ui/BarButton.tsx';
import { Initial } from '#src/ui/Face.tsx';
import { useTheme } from '#src/ui/theme.ts';

/** The person's initial: Settings. */
export function Me() {
  const nav = useNavigation();
  const me = useMe();
  const theme = useTheme();
  return (
    <BarButton label="Settings" onPress={() => nav.navigate('Settings')}>
      {me ? (
        <Initial who={me} size={34} />
      ) : (
        <View style={[s.unknown, { backgroundColor: theme.accent }]}>
          <User size={20} color={theme.onFill} />
        </View>
      )}
    </BarButton>
  );
}

const s = StyleSheet.create({
  unknown: { width: 34, height: 34, borderRadius: 17, alignItems: 'center', justifyContent: 'center' },
});
