// The app with no cluster joined: the office, and the two ways in.
import { useNavigation } from '@react-navigation/native';
import { Image } from 'expo-image';
import { Link2, ScanLine } from 'lucide-react-native';
import { useState } from 'react';
import { StyleSheet, useWindowDimensions, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { withCamera } from '#src/join/joining.ts';
import { OPEN_ON_MAC } from '#src/join/words.ts';
import { Button } from '#src/ui/Button.tsx';
import { useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';
import office from '#assets/office.png';

const PICTURE = { width: 1280, height: 720 };
/** Where the part of the picture a phone shows starts. */
const LEFT = 112;
/** The picture begins under the status bar, whose ground fades into it. */
const TOP = 30;
const SKY = '#e8f2e0';
const CORNER = 28;

export function First() {
  const nav = useNavigation();
  const theme = useTheme();
  const { height } = useWindowDimensions();
  const { top, bottom } = useSafeAreaInsets();
  const [panel, setPanel] = useState(PANEL);
  // At its own size, or larger on a phone it would not fill.
  const scale = Math.max(1, (height - TOP - panel + CORNER) / PICTURE.height);
  const fade = { height: top + 34, experimental_backgroundImage: `linear-gradient(to bottom, ${SKY} 45%, ${SKY}00)` };
  return (
    <View style={s.fill}>
      <Image
        source={office}
        accessible={false}
        contentFit="fill"
        style={[s.office, { width: PICTURE.width * scale, height: PICTURE.height * scale, left: -LEFT * scale }]}
      />
      <View style={[s.fade, fade]} />
      <View
        onLayout={(e) => setPanel(e.nativeEvent.layout.height)}
        style={[s.panel, { backgroundColor: theme.bg, paddingBottom: Math.max(bottom, 16) + 4 }]}
      >
        <Txt kind="head" accessibilityRole="header" style={s.centre}>
          Connect to your Mac
        </Txt>
        <Txt kind="sub" tone="muted" style={[s.centre, s.where]}>
          {OPEN_ON_MAC}
        </Txt>
        <Button label="Scan code" icon={ScanLine} tone="primary" onPress={() => void withCamera(() => nav.navigate('Scan'))} />
        <Button label="Paste link" icon={Link2} onPress={() => nav.navigate('Paste')} />
      </View>
    </View>
  );
}
/** The panel's height until it is measured. */
const PANEL = 260;

const s = StyleSheet.create({
  fill: { flex: 1, backgroundColor: SKY, justifyContent: 'flex-end' },
  office: { position: 'absolute', top: TOP },
  fade: { position: 'absolute', top: 0, left: 0, right: 0 },
  panel: { borderTopLeftRadius: CORNER, borderTopRightRadius: CORNER, paddingHorizontal: 24, paddingTop: 24, gap: 12 },
  centre: { textAlign: 'center' },
  where: { marginTop: -8, marginBottom: 8 },
});
