// What the relay allows, and how to connect directly: opened from the bar that says the phone is on the relay.
import { useNavigation } from '@react-navigation/native';
import { ExternalLink } from 'lucide-react-native';
import { Linking, Pressable, StyleSheet, View } from 'react-native';
import { SheetHead } from '#src/ui/SheetHead.tsx';
import { SIDE, useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

const SECTIONS: { title: string; items: string[] }[] = [
  { title: 'Works', items: ['Chat', 'Requests', 'Tasks'] },
  { title: 'Same network only', items: ['Agent pages', 'Live screens', 'Ports'] },
];

export function RelaySheet() {
  const nav = useNavigation();
  const theme = useTheme();
  return (
    <View style={[s.sheet, { backgroundColor: theme.bg }]}>
      <SheetHead title="Relay" close={() => nav.goBack()} />
      {SECTIONS.map((section) => (
        <View key={section.title} style={s.section}>
          <Txt kind="meta" tone="muted" bold>
            {section.title}
          </Txt>
          {section.items.map((item) => (
            <Txt key={item}>{item}</Txt>
          ))}
        </View>
      ))}
      <View style={s.section}>
        <Txt kind="meta" tone="muted" bold>
          Connect directly
        </Txt>
        <Txt>Same Wi-Fi as the Mac</Txt>
        <Txt>Or Tailscale on both</Txt>
        <Pressable
          accessibilityRole="link"
          style={s.link}
          hitSlop={8}
          onPress={() => void Linking.openURL('https://tailscale.com/download')}
        >
          <Txt tone="link">Get Tailscale</Txt>
          <ExternalLink size={16} color={theme.link} />
        </Pressable>
      </View>
    </View>
  );
}

const s = StyleSheet.create({
  sheet: { paddingHorizontal: SIDE, paddingBottom: 32 },
  section: { gap: 6, paddingTop: 16 },
  link: { flexDirection: 'row', alignItems: 'center', gap: 6, paddingTop: 4 },
});
