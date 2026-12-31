// The sheet of the tasks a pause or a busy device holds from an agent, opened from the bar in its chat.
import { useIsFocused, useNavigation, type StaticScreenProps } from '@react-navigation/native';
import { useEffect, useState } from 'react';
import { ScrollView, StyleSheet, useWindowDimensions, View } from 'react-native';
import { useTask } from '@handline/app-data';
import { useAgentBar } from '#src/chat/AgentBar.tsx';
import { TaskRow, TaskRowShape } from '#src/chat/AgentTasks.tsx';
import { SheetHead } from '#src/ui/SheetHead.tsx';
import { SIDE, useTheme } from '#src/ui/theme.ts';

/** Every task held, the one that starts first on top. */
export function HeldTasks({ route }: StaticScreenProps<{ agent: string }>) {
  const nav = useNavigation();
  const theme = useTheme();
  const { height } = useWindowDimensions();
  const { bar } = useAgentBar(route.params.agent, { moves: false });
  const now = bar?.tasks.length ? { why: bar.subject, tasks: bar.tasks } : null;
  // The last ones stay while the sheet closes.
  const [last, setLast] = useState(now);
  if (now && JSON.stringify(now) !== JSON.stringify(last)) setLast(now);
  const focused = useIsFocused();
  const over = !now && focused;
  useEffect(() => {
    if (over) nav.goBack();
  }, [over, nav]);
  const open = (task: number) => {
    if (!nav.isFocused()) return; // once: a second would close the screen under it
    nav.goBack();
    nav.navigate('Task', { task });
  };
  return (
    <View style={[s.sheet, { backgroundColor: theme.bg, maxHeight: height * 0.85 }]}>
      <View style={s.head}>
        <SheetHead title={last?.why ?? ''} close={() => nav.isFocused() && nav.goBack()} closeRight />
      </View>
      {/* A view of its own: the native sheet moves and resizes a scroll view that is its direct child. */}
      <View style={s.list} collapsable={false}>
        <ScrollView alwaysBounceVertical={false}>
          {last?.tasks.map((task) => (
            <HeldTask key={task} task={task} open={() => open(task)} />
          ))}
        </ScrollView>
      </View>
    </View>
  );
}

function HeldTask({ task, open }: { task: number; open: () => void }) {
  const t = useTask(task).data;
  return t ? <TaskRow t={t} open={open} /> : <TaskRowShape />;
}

const s = StyleSheet.create({
  sheet: { paddingHorizontal: SIDE, paddingBottom: 24 },
  head: { marginBottom: -4 },
  list: { flexShrink: 1 },
});
