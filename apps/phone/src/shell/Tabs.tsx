import { createBottomTabNavigator } from '@react-navigation/bottom-tabs';
import { createNativeStackNavigator, type NativeStackNavigationOptions } from '@react-navigation/native-stack';
import { Inbox, MessageCircle, Building2 } from 'lucide-react-native';
import { useState, type ComponentType } from 'react';
import { StyleSheet, Text, View, type ColorValue } from 'react-native';
import { useRequests } from '@handline/app-data';
import { Agents } from '#src/chat/Agents.tsx';
import { OrderMenu } from '#src/chat/OrderMenu.tsx';
import { useMacAsks } from '#src/requests/MacAsk.tsx';
import { Requests } from '#src/requests/Requests.tsx';
import { useSharesWaiting } from '#src/requests/ShareAsk.tsx';
import { RequestsControls } from '#src/requests/RequestsBar.tsx';
import { Me } from '#src/shell/Me.tsx';
import type { TabScreens, TownScreens } from '#src/shell/nav.ts';
import { TownTab } from '#src/town/TownTab.tsx';
import { useTheme } from '#src/ui/theme.ts';
import { useBottomBar } from '#src/ui/Toast.tsx';

const Tab = createBottomTabNavigator<TabScreens>();
const Stack = createNativeStackNavigator();
const TownStack = createNativeStackNavigator<TownScreens>();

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
function root(title: string, component: ComponentType, { menu, opaque }: { menu?: ComponentType; opaque?: boolean } = {}) {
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
      // Nothing scrolled under the bar reads through it.
      ...(opaque ? { headerBlurEffect: 'none' as const, headerStyle: { backgroundColor: theme.bg }, headerLargeTitleEnabled: false } : {}),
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

const RequestsTab = root('Requests', Requests, { opaque: true, menu: RequestsControls });
const ChatTab = root('Chat', Agents, { menu: OrderMenu });
function TownRoot() {
  const theme = useTheme();
  return (
    <TownStack.Navigator screenOptions={{ headerShown: false, contentStyle: { backgroundColor: theme.bg } }}>
      <TownStack.Screen name="Town list" component={TownTab} />
    </TownStack.Navigator>
  );
}

export function Tabs() {
  const theme = useTheme();
  const count = useRequests().count + useMacAsks().waiting.length + useSharesWaiting().length;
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
      <Tab.Screen
        name="TownTab"
        component={TownRoot}
        options={{ title: 'Town', tabBarIcon: ({ color }) => <Building2 size={24} color={color} /> }}
      />
    </Tab.Navigator>
  );
}

const s = StyleSheet.create({
  bar: { flexDirection: 'row', alignItems: 'center', gap: 10 },
  badge: { position: 'absolute', top: -4, left: 16, minWidth: 18, height: 18, borderRadius: 9, paddingHorizontal: 5, alignItems: 'center' },
  count: { fontSize: 12, lineHeight: 18, fontWeight: '700' },
});
