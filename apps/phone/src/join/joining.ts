// What a join that failed says, and the camera asked for before the scan opens.
import { Camera } from 'expo-camera';
import { Alert, Linking } from 'react-native';
import { saidBy } from '#src/clusters.ts';
import { CAMERA_OFF, CODE_GONE } from '#src/join/words.ts';

const GONE = 'no longer valid'; // the daemon's words for a code used or past its time

/** Says why a join failed; `again` tries another code. */
export function sayFailed(e: unknown, again: { label: string; press: () => void }, cancel?: () => void): void {
  const said = saidBy(e);
  Alert.alert("Couldn't join", said.includes(GONE) ? CODE_GONE : said, [
    { text: 'Cancel', style: 'cancel', onPress: cancel },
    { text: again.label, isPreferred: true, onPress: again.press },
  ]);
}

/** Runs `open` once the camera may be used; a phone that said no before is sent to its settings. */
export async function withCamera(open: () => void): Promise<void> {
  const { granted, canAskAgain } = await Camera.requestCameraPermissionsAsync();
  if (granted) return open();
  if (!canAskAgain)
    Alert.alert('Camera access is off', CAMERA_OFF, [
      { text: 'Cancel', style: 'cancel' },
      { text: 'Open Settings', isPreferred: true, onPress: () => void Linking.openSettings() },
    ]);
}
