// A row of Requests for what a device or an agent needs: its mark, what is missing and who waits, and the button that ends it.
import type { LucideIcon } from 'lucide-react-native';
import type { ReactNode } from 'react';
import { Pressable, StyleSheet, View } from 'react-native';
import { useTheme } from '#src/ui/theme.ts';
import { requestLayout } from '#src/requests/Shapes.tsx';
import { Face } from '#src/ui/Face.tsx';
import { Txt } from '#src/ui/Txt.tsx';

interface Need {
  icon?: LucideIcon;
  /** The agent it is about: its face in place of an icon. */
  who?: string;
  title: string;
  line: string;
  /** Why the last try failed. */
  failed?: string;
  disabled?: boolean;
  onPress: () => void;
  onLongPress?: () => void;
  children: ReactNode;
}

export function NeedRow({ icon: Icon, who, title, line, failed, disabled, onPress, onLongPress, children }: Need) {
  const theme = useTheme();
  return (
    <Pressable
      accessible={false}
      disabled={disabled}
      onPress={onPress}
      onLongPress={onLongPress}
      delayLongPress={400}
      style={({ pressed }) => [requestLayout.row, { borderColor: theme.line }, pressed && { backgroundColor: theme.press }]}
    >
      {who !== undefined && <Face who={who} size={40} />}
      {Icon && (
        <View style={[s.mark, { backgroundColor: theme.raised }]}>
          <Icon size={18} color={theme.ink} />
        </View>
      )}
      <View style={requestLayout.words}>
        <Txt kind="head" accessibilityRole={who ? 'link' : undefined}>
          {title}
        </Txt>
        <Txt kind="sub" tone="muted">
          {line}
        </Txt>
        {failed && (
          <Txt kind="sub" tone="block">
            {failed}
          </Txt>
        )}
        <View style={s.act}>{children}</View>
      </View>
    </Pressable>
  );
}

const s = StyleSheet.create({
  mark: { width: 40, height: 40, borderRadius: 20, alignItems: 'center', justifyContent: 'center' },
  act: { paddingTop: 8, gap: 6 },
});
