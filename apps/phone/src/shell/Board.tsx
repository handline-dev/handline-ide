// One cluster: its own store and connection, for as long as it is the one shown.
import { useEffect, useState, type ReactNode } from 'react';
import { Alert } from 'react-native';
import { Store } from '@handline/app-core/shared';
import { DataProvider, isSettled, why } from '@handline/app-data';
import { DaemonProvider } from '@handline/app-react';
import { DaemonClient, type CallParams, type MethodName, type Methods } from '@handline/client';
import { Link } from '#link';
import { answersOf, connect } from '#src/shell/session.ts';
import type { Cluster } from '#src/clusters.ts';
import { KeptAnswers, type AnswerStore, type KeptAnswer } from '#src/keptAnswers.ts';
import { phonePort } from '#src/port.ts';
import { ClusterId } from '#src/shell/clusterId.ts';
import { TellsView } from '#src/shell/PhoneView.tsx';
import { WithNetworkBar } from '#src/ui/NetworkBar.tsx';
import { WithToast } from '#src/ui/Toast.tsx';
import { notice } from '#src/ui/toasts.ts';

/** A failed write: what could not be done as the title, the reason under it, Try again beside OK when the write can be repeated. */
function sayFailed(text: string, retry?: () => void): void {
  const at = text.indexOf(': ');
  const [title, reason] = at < 0 ? ["Couldn't finish", text] : [text.slice(0, at), text.slice(at + 2)];
  Alert.alert(title, reason, [
    { text: 'OK', style: 'cancel' },
    ...(retry ? [{ text: 'Try again', isPreferred: true, onPress: retry }] : []),
  ]);
}

const storeOf = (cluster: string): AnswerStore => ({
  read: () => phonePort.kept.read<KeptAnswer[]>(answersOf(cluster), []),
  write: (list) => phonePort.kept.write(answersOf(cluster), list.length ? list : undefined),
});

let ids = 0;
const newId = () => `ios-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 8)}-${++ids}`;

/** The client, with each answer of the person's kept on the phone until the computer answered it. */
class PhoneClient extends DaemonClient {
  private readonly kept: KeptAnswers;

  constructor(cluster: string) {
    super({ client: 'ios', connect: (signal) => connect(cluster, signal), newRequestId: newId });
    this.kept = new KeptAnswers(storeOf(cluster), newId);
    this.pressed = (m, p) => this.kept.pressed(m, p);
    this.abandon = (id) => this.kept.abandon(id);
    void this.kept.resend(
      (m, p) => super.call(m, p),
      (e) => !isSettled(e) && notice(why(e)),
    );
  }

  override call<M extends MethodName>(method: M, params: CallParams<M>): Promise<Methods[M]['result']> {
    return this.kept.call((m, p) => super.call(m, p), method, params);
  }
}

export function Board({ cluster, children }: { cluster: Cluster; children: ReactNode }) {
  const [store] = useState(() => new Store(new PhoneClient(cluster.id)));
  useEffect(() => {
    const path = Link.addListener('path', () => store.client.retryNow());
    const front = phonePort.onFront((active) => {
      if (active) store.resumeConnection();
    });
    const told = store.onNotice((n) => n.level === 'fail' && sayFailed(n.text, n.retry));
    return () => {
      path.remove();
      front();
      told();
    };
  }, [store]);
  return (
    <DaemonProvider store={store}>
      <DataProvider daemonId={cluster.id}>
        <WithNetworkBar cluster={cluster.id} retry={() => store.client.retryNow()}>
          <ClusterId.Provider value={cluster.id}>
            <WithToast>
              <TellsView>{children}</TellsView>
            </WithToast>
          </ClusterId.Provider>
        </WithNetworkBar>
      </DataProvider>
    </DaemonProvider>
  );
}
