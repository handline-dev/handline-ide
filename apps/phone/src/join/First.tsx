// The app with no cluster joined: the office, and the two ways in.
import { useIsFocused, useNavigation } from '@react-navigation/native';
import { ClipboardPaste, ScanLine } from 'lucide-react-native';
import { useState } from 'react';
import { StyleSheet, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { withCamera } from '#src/join/joining.ts';
import { OPEN_ON_MAC } from '#src/join/words.ts';
import { useSampleScene } from '#src/town/sampleScene.ts';
import { TownView } from '#src/town/Town.tsx';
import { Button } from '#src/ui/Button.tsx';
import { useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

const SKY = '#e8f2e0';
const CORNER = 28;

export function First() {
  const nav = useNavigation();
  const theme = useTheme();
  const { top, bottom } = useSafeAreaInsets();
  const [panel, setPanel] = useState(PANEL);
  const focused = useIsFocused();
  // The round begins once there is a page to see it on.
  const [ready, setReady] = useState(false);
  const scene = useSampleScene(focused && ready);
  const fade = { height: top + 34, experimental_backgroundImage: `linear-gradient(to bottom, ${SKY} 45%, ${SKY}00)` };
  return (
    <View style={s.fill}>
      {/* The sample office fills what the panel leaves, and is only looked at. */}
      <View style={[s.office, { bottom: panel - CORNER }]} pointerEvents="none">
        <TownView scene={scene} onAgent={noop} onReady={() => setReady(true)} />
      </View>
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
        <Button label="Paste link" icon={ClipboardPaste} onPress={() => nav.navigate('Paste')} />
      </View>
    </View>
  );
}
const noop = () => {};
/** The panel's height until it is measured. */
const PANEL = 260;

const s = StyleSheet.create({
  fill: { flex: 1, backgroundColor: SKY, justifyContent: 'flex-end' },
  office: { position: 'absolute', top: 0, left: 0, right: 0 },
  fade: { position: 'absolute', top: 0, left: 0, right: 0 },
  panel: { borderTopLeftRadius: CORNER, borderTopRightRadius: CORNER, paddingHorizontal: 24, paddingTop: 24, gap: 12 },
  centre: { textAlign: 'center' },
  where: { marginTop: -8, marginBottom: 8 },
});
