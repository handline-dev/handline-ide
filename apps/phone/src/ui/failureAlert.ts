import { Alert } from 'react-native';

let open = false;
/** A failed action as an alert: what it was, the whole reason, OK and Try again. One at a time, so the same failure is said once. */
export function failureAlert(title: string, reason: string, retry?: () => void): void {
  if (open) return;
  open = true;
  const close = () => void (open = false);
  const buttons = [{ text: 'OK', style: 'cancel' as const, onPress: close }];
  if (retry) {
    buttons.push({
      text: 'Try again',
      style: 'cancel' as const,
      onPress: () => {
        close();
        retry();
      },
    });
  }
  Alert.alert(title, reason, buttons, { onDismiss: close });
}
