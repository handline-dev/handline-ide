// The look-only Town: one office drawn by a page in a WebView (the page is a bundled asset). The app feeds it the scene and tells it
// when it is hidden (the tab is off screen or the app is in the background), so it draws no frames then; a tap on a person comes back as
// their agent. One WebView serves every workspace: a new workspace is a new scene.
import { useIsFocused } from '@react-navigation/native';
import { Asset } from 'expo-asset';
import { useEffect, useMemo, useRef, useState } from 'react';
import { AppState, StyleSheet, type ViewStyle, type StyleProp } from 'react-native';
import { WebView, type WebViewMessageEvent } from 'react-native-webview';
import page from '#assets/town/index.html';
import { fromPage, toPage, type Scene } from '#src/town/bridge.ts';
import { useEaselPictures } from '#src/town/useEaselPictures.tsx';
import { useScene } from '#src/town/useScene.ts';

const entry = Asset.fromModule(page);

/** True while the app is in front. */
function useActive(): boolean {
  const [active, setActive] = useState(AppState.currentState === 'active');
  useEffect(() => {
    const sub = AppState.addEventListener('change', (s) => setActive(s === 'active'));
    return () => sub.remove();
  }, []);
  return active;
}

export function Town({ workspace, onAgent, style }: { workspace: string; onAgent: (agent: string) => void; style?: StyleProp<ViewStyle> }) {
  const scene = useScene(workspace);
  const { pictures, readers } = useEaselPictures(scene.office);
  const shown = useMemo(() => ({ ...scene, pictures }), [scene, pictures]);
  return (
    <>
      {readers}
      <TownView scene={shown} onAgent={onAgent} style={style} />
    </>
  );
}

type ViewProps = { scene: Scene; onAgent: (agent: string) => void; onReady?: () => void; style?: StyleProp<ViewStyle> };

/** The page drawing `scene`, whatever it is made of; `onReady` hears that it is loaded. */
export function TownView({ scene, onAgent, onReady, style }: ViewProps) {
  const view = useRef<WebView<object>>(null);
  const [uri, setUri] = useState<string | null>(null);
  // How many times the page has said it is ready: a page loaded again asks for the scene again.
  const [ready, setReady] = useState(0);
  const focused = useIsFocused();
  const active = useActive();
  const visible = focused && active;
  useEffect(() => {
    let live = true;
    void entry.downloadAsync().then((a) => live && setUri(a.localUri ?? a.uri));
    return () => {
      live = false;
    };
  }, []);
  const send = (message: Parameters<typeof toPage>[0]) =>
    view.current?.injectJavaScript(`window.postMessage(${JSON.stringify(toPage(message))}, '*'); true;`);
  // The page is told it is hidden before the scene, and shown again before it too: it rebuilds from the scene it is sent on return.
  useEffect(() => {
    if (ready > 0) send({ type: 'visible', visible });
  }, [ready, visible]);
  useEffect(() => {
    if (ready > 0 && visible) send({ type: 'scene', scene });
  }, [ready, visible, scene]);
  if (!uri) return null;
  const onMessage = (e: WebViewMessageEvent) => {
    const message = fromPage(e.nativeEvent.data);
    if (message?.type === 'ready') {
      setReady((n) => n + 1);
      onReady?.();
    } else if (message?.type === 'agent') onAgent(message.agent);
  };
  return (
    <WebView
      ref={view}
      style={[styles.page, style]}
      source={{ uri }}
      originWhitelist={['*']}
      allowFileAccess
      allowingReadAccessToURL={uri.slice(0, uri.lastIndexOf('/') + 1)}
      scrollEnabled={false}
      bounces={false}
      overScrollMode="never"
      onMessage={onMessage}
      onContentProcessDidTerminate={() => {
        view.current?.reload();
      }}
    />
  );
}

const styles = StyleSheet.create({ page: { flex: 1, backgroundColor: 'transparent' } });
