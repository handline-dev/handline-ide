// The app's screens under one stack, so the back swipe works from every one of them.
import { DarkTheme, DefaultTheme, NavigationContainer } from '@react-navigation/native';
import { createNativeStackNavigator } from '@react-navigation/native-stack';
import { linking, nav, type Screens } from '#src/shell/nav.ts';
import { returnTo } from '#src/shell/returnTo.ts';
import { Tabs } from '#src/shell/Tabs.tsx';
import { AgentPart, PART_TITLE } from '#src/agent/AgentPart.tsx';
import { AgentAccount } from '#src/agent/AgentAccount.tsx';
import { AgentSettings } from '#src/agent/AgentSettings.tsx';
import { AgentTasks } from '#src/chat/AgentTasks.tsx';
import { Conversation } from '#src/chat/Conversation.tsx';
import { HeldTasks } from '#src/chat/HeldTasks.tsx';
import { First } from '#src/join/First.tsx';
import { Invite } from '#src/join/Invite.tsx';
import { Paste } from '#src/join/Paste.tsx';
import { Scan } from '#src/join/Scan.tsx';
import { RunScreen } from '#src/terminal/RunScreen.tsx';
import { RelaySheet } from '#src/shell/RelaySheet.tsx';
import { Login } from '#src/login/Login.tsx';
import { BrowserScreen } from '#src/browser/BrowserScreen.tsx';
import { PageScreen } from '#src/page/PageScreen.tsx';
import { Attach } from '#src/chat/Attach.tsx';
import { Group } from '#src/requests/Group.tsx';
import { Item } from '#src/requests/Item.tsx';
import { Decided, Later } from '#src/requests/LaterDecided.tsx';
import { SettingsStack } from '#src/settings/SettingsStack.tsx';
import { ChangeFiles } from '#src/task/ChangeFiles.tsx';
import { ChangesScreen } from '#src/task/ChangesScreen.tsx';
import { FileScreen } from '#src/task/FileScreen.tsx';
import { RunPlanScreen } from '#src/task/RunPlanScreen.tsx';
import { AssignTo } from '#src/task/AssignTo.tsx';
import { RunOn } from '#src/task/RunOn.tsx';
import { StartOn } from '#src/task/StartOn.tsx';
import { TakeOver } from '#src/task/TakeOver.tsx';
import { Task } from '#src/task/Task.tsx';
import { useTheme } from '#src/ui/theme.ts';
import { Viewer } from '#src/ui/Viewer.tsx';

const Stack = createNativeStackNavigator<Screens>();

/** A sheet as high as what it holds. */
const SHEET = {
  headerShown: false,
  presentation: 'formSheet',
  sheetAllowedDetents: 'fitToContents',
  sheetGrabberVisible: true,
  sheetCornerRadius: 28,
} as const;

/** `joined`: a cluster is shown; without one there are only the ways to join. `ready` runs once a screen can be opened. */
export function Navigator({ joined, ready }: { joined: boolean; ready: () => void }) {
  const theme = useTheme();
  const base = theme.dark ? DarkTheme : DefaultTheme;
  const colors = { ...base.colors, primary: theme.link, background: theme.bg, card: theme.bg, text: theme.ink, border: theme.line };
  return (
    <NavigationContainer ref={nav} linking={joined ? linking : undefined} theme={{ ...base, colors }} onReady={ready}>
      <Stack.Navigator
        UNSTABLE_router={returnTo}
        screenOptions={({ navigation }) => ({
          headerBackButtonDisplayMode: 'minimal',
          headerShadowVisible: false,
          headerTintColor: theme.ink,
          headerTitleAlign: 'center',
          // iOS asks the screen under a see-through one, not the viewer, for the status bar's look.
          statusBarStyle: navigation.getState().routes.at(-1)?.name === 'Pictures' ? 'light' : 'auto',
        })}
      >
        {/* getId: a link from one task, chat or file to another opens a screen of its own over it, or goes back to
            the one already open under it (returnTo). */}
        {joined ? (
          <>
            <Stack.Screen name="Tabs" component={Tabs} options={{ headerShown: false }} />
            <Stack.Screen name="Item" component={Item} options={{ title: '', animationTypeForReplace: 'push' }} />
            <Stack.Screen name="Group" component={Group} options={{ title: '' }} />
            <Stack.Screen name="Later" component={Later} options={{ title: 'Later' }} />
            <Stack.Screen name="Decided" component={Decided} options={{ title: 'Decided' }} />
            <Stack.Screen name="Chat" getId={({ params }) => params.agent} component={Conversation} options={{ title: '' }} />
            <Stack.Screen name="AgentTasks" getId={({ params }) => params.agent} component={AgentTasks} options={{ title: '' }} />
            <Stack.Screen name="AgentSettings" getId={({ params }) => params.agent} component={AgentSettings} options={{ title: '' }} />
            <Stack.Screen
              name="AgentAccount"
              getId={({ params }) => params.agent}
              component={AgentAccount}
              options={{ title: 'Account' }}
            />
            <Stack.Screen
              name="AgentPart"
              getId={({ params }) => `${params.agent}:${params.part}`}
              component={AgentPart}
              options={({ route }) => ({ title: PART_TITLE[route.params.part] })}
            />
            <Stack.Screen
              name="Page"
              getId={({ params }) => `${params.agent}:${params.url}`}
              component={PageScreen}
              options={{ title: '' }}
            />
            <Stack.Screen
              name="Browser"
              getId={({ params }) => `${params.agent}/${params.source}`}
              component={BrowserScreen}
              options={{ headerShown: false, presentation: 'fullScreenModal', statusBarStyle: 'light' }}
            />
            <Stack.Screen name="Task" getId={({ params }) => String(params.task)} component={Task} options={{ title: '' }} />
            <Stack.Screen name="RunPlan" component={RunPlanScreen} options={{ headerShown: false, presentation: 'modal' }} />
            <Stack.Screen
              name="Changes"
              getId={({ params }) => String(params.task)}
              component={ChangesScreen}
              options={{ title: 'Changes' }}
            />
            <Stack.Screen
              name="File"
              getId={({ params: p }) => `${p.task ?? p.agent}:${p.path}`}
              component={FileScreen}
              options={{ title: '' }}
            />
            <Stack.Screen
              name="Pictures"
              component={Viewer}
              options={{ headerShown: false, presentation: 'transparentModal', animation: 'fade' }}
            />
            <Stack.Screen
              name="Run"
              component={RunScreen}
              options={{ headerShown: false, presentation: 'modal', statusBarStyle: 'light' }}
            />
            <Stack.Screen name="Relay" component={RelaySheet} options={{ ...SHEET, sheetAllowedDetents: 'fitToContents' }} />
            <Stack.Screen name="RunOn" component={RunOn} options={{ ...SHEET, sheetAllowedDetents: 'fitToContents' }} />
            <Stack.Screen name="StartOn" component={StartOn} options={{ ...SHEET, sheetAllowedDetents: 'fitToContents' }} />
            <Stack.Screen name="ChangeFiles" component={ChangeFiles} options={{ ...SHEET, sheetAllowedDetents: [0.5, 1] }} />
            <Stack.Screen name="Attach" component={Attach} options={{ ...SHEET, sheetAllowedDetents: [0.2] }} />
            <Stack.Screen name="AssignTo" component={AssignTo} options={{ ...SHEET, sheetAllowedDetents: [0.6, 1] }} />
            <Stack.Screen name="Login" component={Login} options={SHEET} />
            <Stack.Screen name="HeldTasks" component={HeldTasks} options={SHEET} />
            <Stack.Screen name="TakeOver" component={TakeOver} options={SHEET} />
            <Stack.Screen name="Settings" component={SettingsStack} options={{ headerShown: false, presentation: 'modal' }} />
          </>
        ) : (
          <Stack.Screen name="First" component={First} options={{ headerShown: false, statusBarStyle: 'dark' }} />
        )}
        <Stack.Screen
          name="Scan"
          component={Scan}
          // The scanner must be presented above the Settings modal when the phone is already joined.
          options={{ headerShown: false, presentation: joined ? 'fullScreenModal' : 'card', statusBarStyle: 'light' }}
        />
        <Stack.Screen name="Paste" component={Paste} options={{ ...SHEET, sheetAllowedDetents: [0.28] }} />
        <Stack.Screen name="Invite" getId={({ params }) => params.link} component={Invite} options={SHEET} />
      </Stack.Navigator>
    </NavigationContainer>
  );
}
