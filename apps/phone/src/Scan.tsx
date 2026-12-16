import { useRef, useState } from 'react';
import { Linking, Text, View } from 'react-native';
import { CameraView, useCameraPermissions } from 'expo-camera';
import { TextButton } from '#src/Button.tsx';
import { isPairingLink } from '#src/pairingLink.ts';
import { s } from '#src/styles.ts';

/** The camera until it reads a pairing link; another code is said and the camera goes on. */
export function Scan({ found, cancel }: { found: (link: string) => void; cancel: () => void }) {
  const [permission, ask] = useCameraPermissions();
  const [other, setOther] = useState(false);
  const read = useRef(false); // the camera tells the same code many times
  const allow = () => void (permission?.canAskAgain ? ask() : Linking.openSettings());
  const scanned = ({ data }: { data: string }) => {
    if (read.current) return;
    if (!isPairingLink(data)) return setOther(true);
    read.current = true;
    found(data);
  };
  return (
    <View style={s.fill}>
      <View style={s.bar}>
        <Text style={s.name}>{other ? 'Not a Handline code' : 'Scan QR code'}</Text>
        <TextButton label="Cancel" onPress={cancel} />
      </View>
      {permission?.granted ? (
        <CameraView style={s.fill} barcodeScannerSettings={{ barcodeTypes: ['qr'] }} onBarcodeScanned={scanned} />
      ) : (
        <View style={s.middle}>{permission && <TextButton label="Allow the camera" onPress={allow} />}</View>
      )}
    </View>
  );
}
