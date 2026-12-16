import { ActivityIndicator, Pressable, Text } from 'react-native';
import { s } from '#src/styles.ts';

export function Button(props: { label: string; onPress: () => void; busy?: boolean; disabled?: boolean }) {
  const { label, onPress, busy = false, disabled = false } = props;
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={label}
      style={[s.button, disabled && !busy && s.off]}
      onPress={onPress}
      disabled={busy || disabled}
    >
      {busy ? <ActivityIndicator color="#fff" /> : <Text style={s.buttonText}>{label}</Text>}
    </Pressable>
  );
}

export function TextButton({ label, onPress }: { label: string; onPress: () => void }) {
  return (
    <Pressable accessibilityRole="button" accessibilityLabel={label} hitSlop={12} onPress={onPress}>
      <Text style={s.action}>{label}</Text>
    </Pressable>
  );
}
