import { House, RotateCwSquare } from 'lucide-react-native';
import { useState } from 'react';
import { StyleSheet, View } from 'react-native';
import type { ScreenFrame, ScreenInput } from '@handline/client';
import { SIDE_ROOM, UNDER_ROOM, buttonsBeside, type Box } from '#src/browser/frameFit.ts';
import { PageTouch } from '#src/browser/PageTouch.tsx';
import { BESIDE, TypeKeys } from '#src/browser/TypeKeys.tsx';
import { RoundButton } from '#src/ui/Button.tsx';

/** A simulator's picture. Held (`send` given): with Rotate, Home and Keyboard beside it, or under a wide one, never over it. */
export function SimStage({ frame, send }: { frame: ScreenFrame; send?: (event: ScreenInput) => void }) {
  const [box, setBox] = useState<Box>({ width: 0, height: 0 });
  const beside = buttonsBeside(frame, box);
  const room = !send ? null : beside ? s.sides : s.under;
  const wide = frame.width > frame.height;
  return (
    <View style={s.fill} onLayout={(e) => setBox(e.nativeEvent.layout)}>
      <View style={[s.fill, room]}>
        <PageTouch frame={frame} edge={!send} send={send} finger />
      </View>
      {send && (
        <>
          <View style={[s.left, !beside && s.row]}>
            <RoundButton
              {...BESIDE}
              icon={RotateCwSquare}
              label="Rotate"
              onPress={() => send({ kind: 'rotate', to: wide ? 'portrait' : 'left' })}
            />
            <RoundButton {...BESIDE} icon={House} label="Home" onPress={() => send({ kind: 'button', name: 'home' })} />
          </View>
          <TypeKeys beside send={send} />
        </>
      )}
    </View>
  );
}

const s = StyleSheet.create({
  fill: { flex: 1 },
  sides: { paddingHorizontal: SIDE_ROOM },
  under: { paddingBottom: UNDER_ROOM },
  left: { position: 'absolute', left: 4, bottom: 16, gap: 8 },
  row: { flexDirection: 'row' },
});
