// An agent's name or face where it is written: a tap opens the chat with it. A person's is only shown.
import { useNavigation } from '@react-navigation/native';
import type { ReactNode } from 'react';
import { Pressable, View, type StyleProp, type ViewStyle } from 'react-native';
import { isPerson } from '@handline/app-core/shared';
import { useTagOf } from '@handline/app-data';
import { useMe } from '@handline/app-react';
import { BarButton } from '#src/ui/BarButton.tsx';

interface Props {
  who: string;
  /** In the navigation bar, whose buttons are its own kind. */
  inBar?: boolean;
  style?: StyleProp<ViewStyle>;
  children: ReactNode;
}

export function AgentLink({ who, inBar, style, children }: Props) {
  const nav = useNavigation();
  const me = useMe();
  const tagOf = useTagOf();
  if (isPerson(who, me)) return <View style={style}>{children}</View>;
  const label = `Chat with ${tagOf(who)}`;
  const open = () => nav.navigate('Chat', { agent: who });
  if (inBar)
    return (
      <BarButton label={label} onPress={open} style={style}>
        {children}
      </BarButton>
    );
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={label}
      hitSlop={10}
      onPress={open}
      style={({ pressed }) => [style, pressed && { opacity: 0.5 }]}
    >
      {children}
    </Pressable>
  );
}
