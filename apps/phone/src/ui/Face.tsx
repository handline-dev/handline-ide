import { Image } from 'expo-image';
import { useEffect, useMemo, useState } from 'react';
import { StyleSheet, Text, View } from 'react-native';
import { lookKey, looksOf } from '@handline/app-core/look';
import { useAgents, useNameOf, useOwnerOf } from '@handline/app-data';
import { useMe } from '@handline/app-react';
import type { AgentLook } from '@handline/client';
import { faceOf, faceReady } from '#src/ui/faces.ts';
import { useTheme } from '#src/ui/theme.ts';

/** Someone's face: an agent's head as Town draws it, a person's initial in a circle. `who` is their key; a helper draws as its agent. */
export function Face({ who, size = 40 }: { who: string; size?: number }) {
  const key = useOwnerOf()(who);
  const agents = useAgents().data?.agents;
  const look = useMemo(() => looksOf(agents ?? []).get(key), [agents, key]);
  return look ? <Head key={lookKey(look)} look={look} size={size} /> : <Initial who={key} size={size} />;
}

function Head({ look, size }: { look: AgentLook; size: number }) {
  const [uri, setUri] = useState(() => faceReady(look));
  useEffect(() => {
    if (uri) return;
    let live = true;
    faceOf(look).then(
      (u) => live && setUri(u),
      () => undefined, // its place stays empty
    );
    return () => {
      live = false;
    };
  }, [look, uri]);
  return <Image source={uri ? { uri } : undefined} style={{ width: size, height: size }} accessible={false} />;
}

export function Initial({ who, size }: { who: string; size: number }) {
  const theme = useTheme();
  const mine = useMe() === who;
  const name = useNameOf()(who);
  return (
    <View style={[s.initial, { width: size, height: size, backgroundColor: mine ? theme.accent : theme.muted }]}>
      <Text style={[s.letter, { color: theme.onFill, fontSize: size * 0.45 }]}>{(name[0] ?? '?').toUpperCase()}</Text>
    </View>
  );
}

const s = StyleSheet.create({
  initial: { borderRadius: 999, alignItems: 'center', justifyContent: 'center' },
  letter: { fontWeight: '700' },
});
