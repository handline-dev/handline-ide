import { createBottomTabNavigator } from '@react-navigation/bottom-tabs';
import { useNavigation } from '@react-navigation/native';
import { createNativeStackNavigator, type NativeStackNavigationOptions } from '@react-navigation/native-stack';
import { Inbox, MessageCircle, User } from 'lucide-react-native';
import { useState, type ComponentType } from 'react';
import { Pressable, StyleSheet, Text, View, type ColorValue } from 'react-native';
import { useRequests } from '@handline/app-data';
import { useMe } from '@handline/app-react';
import { Agents } from '#src/chat/Agents.tsx';
import { OrderMenu } from '#src/chat/OrderMenu.tsx';
import { Requests } from '#src/requests/Requests.tsx';
import { Initial } from '#src/ui/Face.tsx';
import { useTheme } from '#src/ui/theme.ts';
import { useBottomBar } from '#src/ui/Toast.tsx';

const Tab = createBottomTabNavigator();
const Stack = createNativeStackNavigator();

/** The person's initial: Settings. */
function Me() {
  const nav = useNavigation();
  const me = useMe();
  const theme = useTheme();
  return (
    <Pressable accessibilityRole="button" accessibilityLabel="Settings" hitSlop={8} onPress={() => nav.navigate('Settings')}>
      {me ? (
        <Initial who={me} size={34} />
      ) : (
        <View style={[s.unknown, { backgroundColor: theme.accent }]}>
          <User size={20} color={theme.onFill} />
        </View>
      )}
    </Pressable>
  );
}

/** The tab's own button, then the person's initial. */
function Bar({ menu: Menu }: { menu: ComponentType }) {
  return (
    <View style={s.bar}>
      <Menu />
      <Me />
    </View>
  );
}

/** A tab's own stack, for iOS's large title. */
function root(title: string, component: ComponentType, { menu }: { menu?: ComponentType } = {}) {
  return function Root() {
    const theme = useTheme();
    const options: NativeStackNavigationOptions = {
      title,
      headerLargeTitleEnabled: true,
      headerLargeTitleShadowVisible: false,
      headerRight: menu ? () => <Bar menu={menu} /> : Me,
      headerRightBackgroundVisible: false,
      headerLargeTitleStyle: { color: theme.ink },
      headerTitleStyle: { color: theme.ink },
    };
    return (
      <Stack.Navigator screenOptions={{ contentStyle: { backgroundColor: theme.bg } }}>
        <Stack.Screen name={`${title} list`} component={component} options={options} />
      </Stack.Navigator>
    );
  };
}
/** The inbox with how many wait at its corner. */
function InboxIcon({ color, count }: { color: ColorValue; count: number }) {
  const theme = useTheme();
  return (
    <View>
      <Inbox size={24} color={color} />
      {count > 0 && (
        <View style={[s.badge, { backgroundColor: theme.block }]}>
          <Text style={[s.count, { color: theme.onFill }]}>{count > 99 ? '99+' : count}</Text>
        </View>
      )}
    </View>
  );
}

const RequestsTab = root('Requests', Requests);
const ChatTab = root('Chat', Agents, { menu: OrderMenu });

export function Tabs() {
  const theme = useTheme();
  const { count } = useRequests();
  const [bar, setBar] = useState(0);
  useBottomBar(bar);
  return (
    <Tab.Navigator
      screenOptions={{
        headerShown: false,
        tabBarActiveTintColor: theme.link,
        tabBarInactiveTintColor: theme.muted,
        tabBarStyle: { backgroundColor: theme.bg, borderTopColor: theme.line },
        tabBarBackground: () => <View style={{ flex: 1 }} onLayout={(e) => setBar(e.nativeEvent.layout.height)} />,
      }}
    >
      <Tab.Screen
        name="RequestsTab"
        component={RequestsTab}
        options={{ title: 'Requests', tabBarIcon: ({ color }) => <InboxIcon color={color} count={count} /> }}
      />
      <Tab.Screen
        name="ChatTab"
        component={ChatTab}
        options={{ title: 'Chat', tabBarIcon: ({ color }) => <MessageCircle size={24} color={color} /> }}
      />
    </Tab.Navigator>
  );
}

const s = StyleSheet.create({
  bar: { flexDirection: 'row', alignItems: 'center', gap: 10 },
  unknown: { width: 34, height: 34, borderRadius: 17, alignItems: 'center', justifyContent: 'center' },
  badge: { position: 'absolute', top: -4, left: 16, minWidth: 18, height: 18, borderRadius: 9, paddingHorizontal: 5, alignItems: 'center' },
  count: { fontSize: 12, lineHeight: 18, fontWeight: '700' },
});
