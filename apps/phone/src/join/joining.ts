// What a join that failed says, and the camera asked for before the scan opens.
import { Camera } from 'expo-camera';
import { Alert, Linking, type AlertButton } from 'react-native';
import { saidBy } from '#src/clusters.ts';
import { CAMERA_OFF, CODE_GONE, MAC_OFFLINE } from '#src/join/words.ts';

const OFFLINE = /no owner \w+ on the relay/; // Go's words for a Mac that is not on the relay
const GONE = 'no longer valid'; // the daemon's words for a code used or past its time

/** Says why a join failed; `again` tries another code. */
export function sayFailed(e: unknown, again: { label: string; press: () => void }, cancel?: () => void): void {
  const said = saidBy(e);
  const words = said.includes(GONE) ? CODE_GONE : OFFLINE.test(said) ? MAC_OFFLINE : said;
  Alert.alert(OFFLINE.test(said) ? 'Mac is offline' : "Couldn't join", words, [
    { text: 'Cancel', style: 'cancel', onPress: cancel },
    { text: again.label, isPreferred: true, onPress: again.press },
  ]);
}

/** Runs `open` when the camera is allowed and offers `paste` if the camera is off. */
export async function withCamera(open: () => void, paste?: () => void): Promise<void> {
  const { granted, canAskAgain } = await Camera.requestCameraPermissionsAsync();
  if (granted) return open();
  if (canAskAgain) return;
  const cancel: AlertButton = { text: 'Cancel', style: 'cancel' };
  const settings: AlertButton = { text: 'Open Settings', isPreferred: true, onPress: () => void Linking.openSettings() };
  Alert.alert('Camera access is off', CAMERA_OFF, paste ? [settings, { text: 'Paste link', onPress: paste }, cancel] : [cancel, settings]);
}
