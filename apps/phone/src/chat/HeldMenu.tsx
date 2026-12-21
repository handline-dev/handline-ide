// A held message of mine (the agent does not have it yet): press and hold opens the iOS menu Send now, Copy, Cancel.
import { MenuView } from '@expo/ui/community/menu';
import { setStringAsync } from 'expo-clipboard';
import type { ReactNode } from 'react';
import { Alert, type StyleProp, type ViewStyle } from 'react-native';
import { saidBy } from '#src/clusters.ts';

export function HeldMenu({
  text,
  onSend,
  onCancel,
  style,
  children,
}: {
  text: string;
  onSend: () => void;
  onCancel: () => Promise<unknown>;
  style: StyleProp<ViewStyle>;
  children: ReactNode;
}) {
  const run: Record<string, () => void> = {
    send: onSend,
    copy: () => void setStringAsync(text),
    cancel: () => void onCancel().catch((e: unknown) => Alert.alert("Couldn't cancel", saidBy(e))),
  };
  return (
    <MenuView
      shouldOpenOnLongPress
      style={style}
      onPressAction={({ nativeEvent }) => run[nativeEvent.event]?.()}
      actions={[
        { id: 'send', title: 'Send now', image: 'arrow.up' },
        { id: 'copy', title: 'Copy', image: 'doc.on.doc', attributes: { hidden: !text } },
        { id: 'cancel', title: 'Cancel', image: 'xmark', attributes: { destructive: true } },
      ]}
    >
      {children}
    </MenuView>
  );
}
