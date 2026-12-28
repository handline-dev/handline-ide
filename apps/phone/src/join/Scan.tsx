// The camera over the whole screen until it reads a pairing code, then the join.
import { useNavigation } from '@react-navigation/native';
import { CameraView } from 'expo-camera';
import { ChevronLeft, ClipboardPaste } from 'lucide-react-native';
import { useEffect, useRef, useState } from 'react';
import { ActivityIndicator, StyleSheet, Text, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { clusters } from '#src/shell/session.ts';
import { sayFailed } from '#src/join/joining.ts';
import { OPEN_ON_MAC } from '#src/join/words.ts';
import { isPairingLink } from '#src/pairingLink.ts';
import { Button, RoundButton } from '#src/ui/Button.tsx';

const FRAME = 270;

export function Scan() {
  const nav = useNavigation();
  const { top, bottom } = useSafeAreaInsets();
  const [joining, setJoining] = useState(false);
  const [camera, setCamera] = useState(true); // false on a device with no camera
  useEffect(() => void CameraView.isAvailableAsync().then(setCamera, () => setCamera(false)), []);
  const read = useRef(false); // the camera tells the same code many times
  const again = () => {
    read.current = false;
    setJoining(false);
  };
  const scanned = ({ data }: { data: string }) => {
    if (read.current || !isPairingLink(data)) return;
    read.current = true;
    setJoining(true);
    // Joined, the app shows the new cluster in place of this screen.
    clusters.join(data).catch((e: unknown) => sayFailed(e, { label: 'Scan again', press: again }, () => nav.goBack()));
  };
  return (
    <View style={s.black}>
      <CameraView style={StyleSheet.absoluteFill} barcodeScannerSettings={{ barcodeTypes: ['qr'] }} onBarcodeScanned={scanned} />
      <Shade />
      <View style={[s.bar, { top: top + 4 }]} pointerEvents="box-none">
        <RoundButton label="Back" icon={ChevronLeft} size={44} ground="#ffffff33" ink="#ffffff" onPress={() => nav.goBack()} />
        <Text accessibilityRole="header" style={s.title}>
          Scan code
        </Text>
        <View style={s.even} />
      </View>
      <View style={s.middle} pointerEvents="none">
        <View style={s.frame}>
          {CORNERS.map((c, i) => (
            <View key={i} style={[s.corner, c, { borderColor: joining ? '#34c77b' : '#ffffff' }]} />
          ))}
        </View>
        <View style={s.under}>
          {joining ? (
            <View style={s.joining}>
              <ActivityIndicator color="#ffffff" />
              <Text style={s.title}>Joining</Text>
            </View>
          ) : !camera ? (
            <Text style={s.hint}>Camera unavailable</Text>
          ) : (
            <Text style={s.hint}>{OPEN_ON_MAC}</Text>
          )}
        </View>
      </View>
      {!joining && (
        <View style={[s.foot, { bottom: bottom + 12 }]}>
          <Button label="Paste link" icon={ClipboardPaste} tone="overCamera" onPress={() => nav.navigate('Paste')} />
        </View>
      )}
    </View>
  );
}

/** The camera darkened around the frame. */
const Shade = () => (
  <View style={StyleSheet.absoluteFill} pointerEvents="none">
    <View style={s.shade} />
    <View style={s.across}>
      <View style={s.shade} />
      <View style={s.hole} />
      <View style={s.shade} />
    </View>
    <View style={s.shade} />
  </View>
);

const ARM = 34;
const ROUND = 24;
const CORNERS = [
  { left: 0, top: 0, borderLeftWidth: 4, borderTopWidth: 4, borderTopLeftRadius: ROUND },
  { right: 0, top: 0, borderRightWidth: 4, borderTopWidth: 4, borderTopRightRadius: ROUND },
  { left: 0, bottom: 0, borderLeftWidth: 4, borderBottomWidth: 4, borderBottomLeftRadius: ROUND },
  { right: 0, bottom: 0, borderRightWidth: 4, borderBottomWidth: 4, borderBottomRightRadius: ROUND },
] as const;

const s = StyleSheet.create({
  black: { flex: 1, backgroundColor: '#101114' },
  shade: { flex: 1, backgroundColor: '#00000073' },
  across: { flexDirection: 'row', height: FRAME },
  hole: { width: FRAME },
  bar: { position: 'absolute', left: 16, right: 16, flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between' },
  even: { width: 44 },
  title: { color: '#ffffff', fontSize: 17, fontWeight: '600' },
  middle: { ...StyleSheet.absoluteFill, alignItems: 'center', justifyContent: 'center' },
  frame: { width: FRAME, height: FRAME },
  corner: { position: 'absolute', width: ARM, height: ARM },
  under: { position: 'absolute', top: '50%', marginTop: FRAME / 2 + 24, left: 24, right: 24, alignItems: 'center' },
  joining: { flexDirection: 'row', alignItems: 'center', gap: 10 },
  hint: { color: '#ffffffcc', fontSize: 15, lineHeight: 20, textAlign: 'center' },
  foot: { position: 'absolute', left: 24, right: 24 },
});
