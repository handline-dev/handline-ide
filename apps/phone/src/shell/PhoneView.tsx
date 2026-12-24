// The phone's view of an agent's page (what lays a page out at the phone's size): the daemon hears the view and each press or type while the
// phone is on the same network (webtab.view is refused over the relay), and the view is what a screen takes a page with (screen.take).
import { useEffect, useState, type ReactNode } from 'react';
import { AppState, useWindowDimensions, View } from 'react-native';
import { useTellView, type PhoneView } from '@handline/app-data';
import { useClusterId } from '#src/shell/clusterId.ts';
import { usePhoneNetwork } from '#src/shell/session.ts';

/** This phone's view in CSS pixels (points): the window's size, as a touch device. */
export function usePhoneView(): PhoneView {
  const { width, height } = useWindowDimensions();
  return { width: Math.round(width), height: Math.round(height), touch: true };
}

/** Whether the app is in front. */
function useFront(): boolean {
  const [front, setFront] = useState(AppState.currentState === 'active');
  useEffect(() => {
    const sub = AppState.addEventListener('change', (s) => setFront(s === 'active'));
    return () => sub.remove();
  }, []);
  return front;
}

/** Tells the daemon this phone's view and when it was last pressed, over a direct door and while the app is in front. */
export function TellsView({ children }: { children: ReactNode }) {
  const cluster = useClusterId();
  const direct = usePhoneNetwork(cluster).way === 'direct';
  const front = useFront();
  const view = usePhoneView();
  const used = useTellView(view, direct && front);
  // A touch anywhere in the app is a press; typing starts with one.
  return (
    <View style={{ flex: 1 }} onTouchStart={used}>
      {children}
    </View>
  );
}
