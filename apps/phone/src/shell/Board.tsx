// One cluster: its own store and connection, for as long as it is the one shown.
import { useEffect, useState, type ReactNode } from 'react';
import { Alert } from 'react-native';
import { Store } from '@handline/app-core/shared';
import { DataProvider, settledOf, why } from '@handline/app-data';
import { DaemonProvider } from '@handline/app-react';
import { DaemonClient, type CallParams, type MethodName, type Methods } from '@handline/client';
import { Link } from '#link';
import { answersOf, connect } from '#src/shell/session.ts';
import type { Cluster } from '#src/clusters.ts';
import { KeptAnswers, type AnswerStore, type KeptAnswer } from '#src/keptAnswers.ts';
import { Baker } from '#src/marks/Baker.tsx';
import { phonePort } from '#src/port.ts';
import { ClusterId } from '#src/shell/clusterId.ts';
import { TellsView } from '#src/shell/PhoneView.tsx';
import { WithNetworkBar } from '#src/ui/NetworkBar.tsx';
import { WithToast } from '#src/ui/Toast.tsx';
import { notice } from '#src/ui/toasts.ts';

const storeOf = (cluster: string): AnswerStore => ({
  read: () => phonePort.kept.read<KeptAnswer[]>(answersOf(cluster), []),
  write: (list) => phonePort.kept.write(answersOf(cluster), list.length ? list : undefined),
});

type StoreNotice = Parameters<Parameters<Store['onNotice']>[0]>[0];

let open = false;
/** A failed action as an alert: what it was, the whole reason, OK and Try again. One at a time, so the same failure is said once. */
function tellFailure(n: StoreNotice): void {
  if (open) return;
  open = true;
  const [title] = n.text.split(': ');
  const close = () => void (open = false);
  const buttons = [{ text: 'OK', style: 'cancel' as const, onPress: close }];
  if (n.retry) {
    const retry = n.retry;
    buttons.push({
      text: 'Try again',
      style: 'cancel' as const,
      onPress: () => {
        close();
        retry();
      },
    });
  }
  Alert.alert(title, n.reason ?? n.text, buttons, { onDismiss: close });
}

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
      (e) => {
        // Its end already held elsewhere: the daemon's sentence, as a result with a check.
        const settled = settledOf(e);
        if (settled) notice(settled.reason, { check: true });
        else notice(why(e));
      },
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
    const told = store.onNotice((n) => n.level === 'fail' && tellFailure(n));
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
              <TellsView>
                {children}
                <Baker cluster={cluster.id} />
              </TellsView>
            </WithToast>
          </ClusterId.Provider>
        </WithNetworkBar>
      </DataProvider>
    </DaemonProvider>
  );
}
