// The Settings sheet's own stack, so an account's screen is pushed inside the sheet with Settings to go back to.
import { createNativeStackNavigator, type NativeStackNavigationProp } from '@react-navigation/native-stack';
import type { Screens } from '#src/shell/nav.ts';
import { AccountScreen, AccountTitle } from '#src/settings/AccountScreen.tsx';
import { DevicesScreen, PeopleScreen } from '#src/settings/ClusterLists.tsx';
import { YouScreen } from '#src/settings/YouScreen.tsx';
import { Settings } from '#src/settings/Settings.tsx';
import { useTheme } from '#src/ui/theme.ts';

// A type, as React Navigation asks: an interface is not a param list to it.
export type SettingsScreens = {
  Home: undefined;
  You: undefined;
  People: undefined;
  Devices: undefined;
  /** One AI account, by its name. */
  Account: { account: string };
};

/** The sheet's screens and the app's own, which a screen in the sheet opens over it. */
export type SettingsNav = NativeStackNavigationProp<SettingsScreens & Screens>;

const Stack = createNativeStackNavigator<SettingsScreens>();

export function SettingsStack() {
  const theme = useTheme();
  const ground = theme.dark ? theme.bg : theme.raised;
  return (
    <Stack.Navigator
      screenOptions={{
        contentStyle: { backgroundColor: ground },
        headerStyle: { backgroundColor: ground },
        headerShadowVisible: false,
        headerTintColor: theme.link,
      }}
    >
      <Stack.Screen name="Home" component={Settings} options={{ headerShown: false }} />
      <Stack.Screen name="You" component={YouScreen} options={{ headerBackTitle: 'Settings', title: 'You' }} />
      <Stack.Screen name="People" component={PeopleScreen} options={{ headerBackTitle: 'Settings', title: 'People' }} />
      <Stack.Screen name="Devices" component={DevicesScreen} options={{ headerBackTitle: 'Settings', title: 'Devices' }} />
      <Stack.Screen
        name="Account"
        component={AccountScreen}
        options={({ route }) => ({ headerBackTitle: 'Settings', headerTitle: () => <AccountTitle name={route.params.account} /> })}
      />
    </Stack.Navigator>
  );
}
