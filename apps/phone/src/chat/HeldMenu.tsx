// A held message of mine (the agent does not have it yet): press and hold opens the iOS menu Send now, Copy, Cancel.
import { Button, ContextMenu, Host, RNHostView } from '@expo/ui/swift-ui';
import { setStringAsync } from 'expo-clipboard';
import type { ReactElement } from 'react';
import { Alert } from 'react-native';
import { saidBy } from '#src/clusters.ts';

export function HeldMenu({
  text,
  onSend,
  onCancel,
  children,
}: {
  text: string;
  onSend: () => void;
  onCancel: () => Promise<unknown>;
  children: ReactElement;
}) {
  return (
    <Host matchContents={{ vertical: true }}>
      <ContextMenu>
        <ContextMenu.Items>
          <Button label="Send now" systemImage="arrow.up" onPress={onSend} />
          {!!text && <Button label="Copy" systemImage="doc.on.doc" onPress={() => void setStringAsync(text)} />}
          <Button
            label="Cancel"
            systemImage="xmark"
            role="destructive"
            onPress={() => void onCancel().catch((e: unknown) => Alert.alert("Couldn't cancel", saidBy(e)))}
          />
        </ContextMenu.Items>
        <ContextMenu.Trigger>
          <RNHostView matchContents={{ vertical: true }}>{children}</RNHostView>
        </ContextMenu.Trigger>
      </ContextMenu>
    </Host>
  );
}
