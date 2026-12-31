import { Keyboard } from 'lucide-react-native';
import { useRef, type ComponentRef } from 'react';
import { Pressable, StyleSheet, TextInput, View } from 'react-native';
import type { ScreenInput } from '@handline/client';
import { RoundButton } from '#src/ui/Button.tsx';
import { useTheme } from '#src/ui/theme.ts';

/** The look of a round button on the black ground beside a held device. */
export const BESIDE = { size: 44, ground: '#2a2a2d', ink: '#ffffff' };

/** How long after a press its button may still be redrawn (ms). A redraw as the keyboard starts makes the room above it (KeyboardRoom)
 *  jump instead of moving with it. */
const PRESS_DRAWN = 150;

const key = (name: string): ScreenInput[] => [
  { kind: 'key', action: 'down', key: name, code: name },
  { kind: 'key', action: 'up', key: name, code: name },
];

/** The keyboard button over a held page, or `beside` a held device: it brings up the phone's keyboard (beside a device, puts it away
 *  too), and what is typed goes in. */
export function TypeKeys({ send, beside = false }: { send: (event: ScreenInput) => void; beside?: boolean }) {
  const theme = useTheme();
  const input = useRef<ComponentRef<typeof TextInput>>(null);
  const flip = () => setTimeout(() => (input.current?.isFocused() ? input.current.blur() : input.current?.focus()), PRESS_DRAWN);
  return (
    <>
      <TextInput
        ref={input}
        value=""
        autoCapitalize="none"
        autoCorrect={false}
        blurOnSubmit={false}
        onChangeText={(text) => text && send({ kind: 'text', text })}
        onKeyPress={(e) => e.nativeEvent.key === 'Backspace' && key('Backspace').forEach(send)}
        onSubmitEditing={() => key('Enter').forEach(send)}
        style={s.hidden}
      />
      {beside ? (
        <View style={s.beside}>
          <RoundButton {...BESIDE} icon={Keyboard} label="Keyboard" onPress={flip} />
        </View>
      ) : (
        <Pressable
          accessibilityRole="button"
          accessibilityLabel="Keyboard"
          onPress={() => input.current?.focus()}
          style={[s.button, { backgroundColor: theme.bg, borderColor: theme.line }]}
        >
          <Keyboard size={22} color={theme.ink} />
        </Pressable>
      )}
    </>
  );
}

const s = StyleSheet.create({
  hidden: { position: 'absolute', width: 1, height: 1, opacity: 0 },
  beside: { position: 'absolute', right: 4, bottom: 16 },
  button: {
    position: 'absolute',
    right: 16,
    bottom: 16,
    width: 44,
    height: 44,
    borderRadius: 22,
    borderWidth: StyleSheet.hairlineWidth,
    alignItems: 'center',
    justifyContent: 'center',
  },
});
