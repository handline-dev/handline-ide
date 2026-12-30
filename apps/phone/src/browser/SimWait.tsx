import { SAME_NETWORK_ONLY } from '@handline/client';
import type { Watched } from '@handline/app-data';
import { RotateCw, Smartphone } from 'lucide-react-native';
import { useEffect, useState } from 'react';
import { ActivityIndicator, StyleSheet, View } from 'react-native';
import { Button } from '#src/ui/Button.tsx';
import { SIDE } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

const LATE_MS = 15_000; // no picture by then: it is said not to answer
const DIM = '#9a9a9f';

/** A simulator with no picture yet: connecting, then, when it ended, was refused or took too long, that it did not answer. Give it a new
 *  key for each try. */
export function SimWait({ watched, again }: { watched: Watched; again: () => void }) {
  const [late, setLate] = useState(false);
  useEffect(() => {
    const timer = setTimeout(() => setLate(true), LATE_MS);
    return () => clearTimeout(timer);
  }, []);
  if (!late && !watched.ended && !watched.failed)
    return (
      <View style={s.box}>
        <ActivityIndicator color={DIM} />
        <Txt style={s.dim}>Connecting</Txt>
      </View>
    );
  const relay = watched.failed === SAME_NETWORK_ONLY;
  return (
    <View style={s.box}>
      <Smartphone size={32} color={DIM} />
      <Txt style={s.white}>{relay ? 'Same network only' : 'The simulator did not answer'}</Txt>
      <Button label="Try again" icon={RotateCw} tone="primary" onPress={again} style={s.wide} />
    </View>
  );
}

const s = StyleSheet.create({
  box: { flex: 1, alignItems: 'center', justifyContent: 'center', gap: 16, paddingHorizontal: SIDE * 2 },
  dim: { color: DIM },
  white: { color: '#fff' },
  wide: { alignSelf: 'stretch' },
});
