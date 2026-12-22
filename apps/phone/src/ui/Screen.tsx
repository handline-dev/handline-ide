import { useHeaderHeight } from '@react-navigation/elements';
import { useEffect, useState, type ReactNode } from 'react';
import { ActivityIndicator, Keyboard, KeyboardAvoidingView, StyleSheet, View, type LayoutChangeEvent } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { ICON_SPEC } from '@handline/app-ui';
import { TextButton } from '#src/ui/Button.tsx';
import { usePushedDown } from '#src/ui/NetworkBar.tsx';
import { useTheme } from '#src/ui/theme.ts';
import { useBottomBar } from '#src/ui/Toast.tsx';
import { Txt } from '#src/ui/Txt.tsx';

/** The keyboard's height while it is up, else 0. */
function useKeyboard(): number {
  const [height, setHeight] = useState(0);
  useEffect(() => {
    const on = [
      Keyboard.addListener('keyboardWillShow', (e) => setHeight(e.endCoordinates.height)),
      Keyboard.addListener('keyboardWillHide', () => setHeight(0)),
    ];
    return () => on.forEach((x) => x.remove());
  }, []);
  return height;
}

/** A pushed screen: its content, and a bar that stands on the keyboard while one is up. */
export function Screen({ children, bar }: { children: ReactNode; bar?: ReactNode }) {
  const theme = useTheme();
  const header = useHeaderHeight() + usePushedDown();
  const { bottom } = useSafeAreaInsets();
  const keyboard = useKeyboard();
  const [height, setHeight] = useState(0);
  useBottomBar(bar ? height + keyboard : 0);
  return (
    <KeyboardAvoidingView behavior="padding" keyboardVerticalOffset={header} style={[s.fill, { backgroundColor: theme.bg }]}>
      <View style={s.fill}>{children}</View>
      {bar && (
        <View
          onLayout={(e: LayoutChangeEvent) => setHeight(e.nativeEvent.layout.height)}
          style={{ paddingBottom: keyboard ? 0 : bottom, backgroundColor: theme.bg }}
        >
          {bar}
        </View>
      )}
    </KeyboardAvoidingView>
  );
}

/** A read's place until it is there: turning, or why not with Retry. */
export function Waiting({ failed, retry }: { failed: boolean; retry: () => void }) {
  return (
    <View style={s.middle}>
      {failed ? (
        <>
          <Txt tone="muted">Did not load</Txt>
          <TextButton label={ICON_SPEC.retry[1]} onPress={retry} />
        </>
      ) : (
        <ActivityIndicator />
      )}
    </View>
  );
}

const s = StyleSheet.create({
  fill: { flex: 1 },
  middle: { flexGrow: 1, minHeight: 160, alignItems: 'center', justifyContent: 'center', gap: 12 },
});
