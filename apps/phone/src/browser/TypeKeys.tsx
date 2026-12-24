import { Keyboard } from 'lucide-react-native';
import { useRef, type ComponentRef } from 'react';
import { Pressable, StyleSheet, TextInput } from 'react-native';
import type { ScreenInput } from '@handline/client';
import { useTheme } from '#src/ui/theme.ts';

const key = (name: string): ScreenInput[] => [
  { kind: 'key', action: 'down', key: name, code: name },
  { kind: 'key', action: 'up', key: name, code: name },
];

/** The keyboard button over a held page: it brings up the phone's keyboard, and what is typed goes into the page. */
export function TypeKeys({ send }: { send: (event: ScreenInput) => void }) {
  const theme = useTheme();
  const input = useRef<ComponentRef<typeof TextInput>>(null);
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
      <Pressable
        accessibilityRole="button"
        accessibilityLabel="Keyboard"
        onPress={() => input.current?.focus()}
        style={[s.button, { backgroundColor: theme.bg, borderColor: theme.line }]}
      >
        <Keyboard size={22} color={theme.ink} />
      </Pressable>
    </>
  );
}

const s = StyleSheet.create({
  hidden: { position: 'absolute', width: 1, height: 1, opacity: 0 },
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
