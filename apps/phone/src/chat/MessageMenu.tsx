// A message pressed and held: the iOS menu Copy, Reference (the next message answers this one) and, on an agent's, Listen.
import { MenuView } from '@expo/ui/community/menu';
import { setStringAsync } from 'expo-clipboard';
import type { ReactNode } from 'react';
import type { StyleProp, ViewStyle } from 'react-native';
import { renderRefs } from '@handline/app-core/shared';
import { useDirectory } from '@handline/app-data';

interface Props {
  text: string;
  /** None on a message the daemon has not numbered yet: nothing can answer it. */
  onReference?: () => void;
  onListen?: () => void;
  style?: StyleProp<ViewStyle>;
  children: ReactNode;
}

export function MessageMenu({ text, onReference, onListen, style, children }: Props) {
  const dir = useDirectory();
  const run: Record<string, (() => void) | undefined> = {
    copy: () => void setStringAsync(renderRefs(dir, text)),
    reference: onReference,
    listen: onListen,
  };
  return (
    <MenuView
      shouldOpenOnLongPress
      style={style}
      onPressAction={({ nativeEvent }) => run[nativeEvent.event]?.()}
      actions={[
        { id: 'copy', title: 'Copy', image: 'doc.on.doc', attributes: { hidden: !text } },
        { id: 'reference', title: 'Reference', image: 'quote.opening', attributes: { hidden: !onReference } },
        { id: 'listen', title: 'Listen', image: 'speaker.wave.2', attributes: { hidden: !onListen || !text } },
      ]}
    >
      {children}
    </MenuView>
  );
}
