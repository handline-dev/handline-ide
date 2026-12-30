// The Run on menu, opened from what it is drawn around. The system's own menu, whose items carry a second line: the app's MenuView has none.
import { Host, Menu, RNHostView, Section, Text, Toggle } from '@expo/ui/swift-ui';
import { accessibilityLabel } from '@expo/ui/swift-ui/modifiers';
import type { ReactNode } from 'react';
import { View, type StyleProp, type ViewStyle } from 'react-native';
import type { RunOn } from '@handline/app-data';

type RunOnChoice = RunOn['shared'][number];

export function RunOnMenu({
  runOn,
  label,
  style,
  children,
}: {
  runOn: RunOn;
  label: string;
  style?: StyleProp<ViewStyle>;
  children: ReactNode;
}) {
  const items = (choices: RunOnChoice[]) => choices.map((c) => <Choice key={c.to} choice={c} pick={() => runOn.move(c.to)} />);
  return (
    <Host style={style} matchContents={!style} ignoreSafeArea="all">
      <Menu
        modifiers={[accessibilityLabel(label)]}
        label={
          <RNHostView matchContents>
            <View pointerEvents="none" style={style}>
              {children}
            </View>
          </RNHostView>
        }
      >
        <Section title="Run on">{items(runOn.shared)}</Section>
        {runOn.own.length > 0 && <Section>{items(runOn.own)}</Section>}
      </Menu>
    </Host>
  );
}

function Choice({ choice, pick }: { choice: RunOnChoice; pick: () => void }) {
  const marks = [choice.leastBusy && `${choice.leastBusy} now`, choice.shared && 'Shared', choice.loginMissing && 'Not logged in'];
  const sub = marks.filter(Boolean).join(' · ');
  return (
    <Toggle isOn={choice.current} onIsOnChange={pick}>
      <Text>{choice.title}</Text>
      {sub !== '' && <Text>{sub}</Text>}
    </Toggle>
  );
}

/** Whether there is anywhere to move the task to. */
export const hasChoices = (runOn: RunOn): boolean => runOn.shared.length + runOn.own.length > 0;
