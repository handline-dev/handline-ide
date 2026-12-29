// A button in the navigation bar. iOS takes a tap on the bar as "go to the top of the page" unless a control of its own has it, and a
// Pressable is none to it: the page behind jumped as the button was pressed. So the press is a SwiftUI button's, around what it shows.
import { Button, Host, RNHostView } from '@expo/ui/swift-ui';
import { accessibilityLabel, buttonStyle } from '@expo/ui/swift-ui/modifiers';
import type { ReactNode } from 'react';
import { View, type StyleProp, type ViewStyle } from 'react-native';

export function BarButton({
  label,
  onPress,
  style,
  children,
}: {
  label: string;
  onPress: () => void;
  style?: StyleProp<ViewStyle>;
  children: ReactNode;
}) {
  return (
    <Host matchContents ignoreSafeArea="all">
      <Button onPress={onPress} modifiers={[buttonStyle('plain'), accessibilityLabel(label)]}>
        <RNHostView matchContents>
          <View pointerEvents="none" style={style}>
            {children}
          </View>
        </RNHostView>
      </Button>
    </Host>
  );
}
