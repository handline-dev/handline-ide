import { useState } from 'react';
import { Text, TextInput, View } from 'react-native';
import { Button, TextButton } from '#src/Button.tsx';
import { saidBy } from '#src/clusters.ts';
import { isPairingLink } from '#src/pairingLink.ts';
import { Scan } from '#src/Scan.tsx';
import { s } from '#src/styles.ts';

/** The first start, and a join beside the clusters there are, which can be cancelled. A link the app was opened with is filled in and
 *  joins only once the person presses Join. */
export function Join(props: { link: string; join: (link: string) => Promise<void>; cancel?: () => void }) {
  const { join, cancel } = props;
  const [link, setLink] = useState(props.link);
  const [scanning, setScanning] = useState(false);
  const [busy, setBusy] = useState(false);
  const [fail, setFail] = useState('');
  const go = (from: string) => {
    setBusy(true);
    setFail('');
    join(from).catch((e: unknown) => {
      setBusy(false);
      setFail(saidBy(e));
    });
  };
  if (scanning)
    return (
      <Scan
        found={(text) => {
          setScanning(false);
          setLink(text);
          go(text);
        }}
        cancel={() => setScanning(false)}
      />
    );
  return (
    <View style={s.fill}>
      <View style={s.bar}>
        <Text style={s.name}>Join a cluster</Text>
        {cancel && !busy && <TextButton label="Cancel" onPress={cancel} />}
      </View>
      <View style={s.form}>
        <Button label="Scan QR code" onPress={() => setScanning(true)} disabled={busy} />
        <TextInput
          accessibilityLabel="Link"
          style={s.input}
          value={link}
          onChangeText={setLink}
          placeholder="Or paste the link"
          autoCapitalize="none"
          autoCorrect={false}
          editable={!busy}
        />
        <Button label="Join" onPress={() => go(link)} busy={busy} disabled={!isPairingLink(link)} />
        {!!fail && (
          <View>
            <Text style={s.fail}>Could not join</Text>
            <Text style={s.sub}>{fail}</Text>
          </View>
        )}
      </View>
    </View>
  );
}
