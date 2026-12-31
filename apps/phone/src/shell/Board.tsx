// One cluster: its own store and connection, for as long as it is the one shown.
import { useEffect, useState, type ReactNode } from 'react';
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
import { failureAlert } from '#src/ui/failureAlert.ts';
import { WithNetworkBar } from '#src/ui/NetworkBar.tsx';
import { WithToast } from '#src/ui/Toast.tsx';
import { notice } from '#src/ui/toasts.ts';

const storeOf = (cluster: string): AnswerStore => ({
  read: () => phonePort.kept.read<KeptAnswer[]>(answersOf(cluster), []),
  write: (list) => phonePort.kept.write(answersOf(cluster), list.length ? list : undefined),
});

type StoreNotice = Parameters<Parameters<Store['onNotice']>[0]>[0];

/** The store's failed action, said by the alert. */
function tellFailure(n: StoreNotice): void {
  const [title] = n.text.split(': ');
  failureAlert(title, n.reason ?? n.text, n.retry);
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
