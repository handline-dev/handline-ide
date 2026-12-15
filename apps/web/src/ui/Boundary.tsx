import { failedOnly, onRetryMoment, QueryErrorResetBoundary, useQueries } from '@handline/app-data';
import { RefreshCw, RotateCw, TriangleAlert } from 'lucide-react';
import { Component, Suspense, type ReactNode } from 'react';
import { Button } from '#src/ui/Button.tsx';

type Failed = (retry: () => void, busy: boolean) => ReactNode;

type CatchProps = { failed: Failed; onReset: () => void; queries: ReturnType<typeof useQueries>; children: ReactNode };

/** At a retry moment the failed reads are read again in place, Retry busy and nothing moving; the view is drawn once they are in. */
class Catch extends Component<CatchProps, { error: boolean; busy: boolean }> {
  state = { error: false, busy: false };
  private off = () => {};
  static getDerivedStateFromError() {
    return { error: true };
  }
  componentDidMount() {
    this.off = onRetryMoment(() => void this.again());
  }
  componentWillUnmount() {
    this.off();
  }
  private async again() {
    if (!this.state.error || this.state.busy) return;
    const failed = this.props.queries.getQueryCache().findAll({ predicate: failedOnly });
    if (failed.length === 0) return;
    this.setState({ busy: true });
    await Promise.all(failed.map((q) => q.fetch().catch(() => undefined /* the failure stays in the query's state, read below */)));
    // The cache does not say which failed reads are this view's, so it draws again when any came in; one of its own still failed
    // throws again at once from the cache, with no loading between (no reset, so the remount does not read it again).
    this.setState({ busy: false, error: failed.every(failedOnly) });
  }
  render() {
    if (!this.state.error) return this.props.children;
    return this.props.failed(() => {
      this.props.onReset();
      this.setState({ error: false });
    }, this.state.busy);
  }
}

/** A view that reads with suspense: `loading` until its first data is in, `failed` (with a retry that reads again) when a read
 * throws. Later reads in it (an older page, a live line) do not show `loading` again. */
export function Boundary({ loading, failed, children }: { loading: ReactNode; failed: Failed; children: ReactNode }) {
  const queries = useQueries();
  return (
    <QueryErrorResetBoundary>
      {({ reset }) => (
        <Catch failed={failed} onReset={reset} queries={queries}>
          <Suspense fallback={loading}>{children}</Suspense>
        </Catch>
      )}
    </QueryErrorResetBoundary>
  );
}

/** `failed` for a whole panel or the app: the part that broke says so and offers a retry or a page reload, and the rest stays up. */
export const brokenView =
  (what: string): Failed =>
  (retry) => (
    <div className="flex h-full min-h-0 flex-1 flex-col items-center justify-center gap-5 p-6 text-center">
      <TriangleAlert size={40} className="text-danger" />
      <p className="text-base text-fg">{what} stopped working</p>
      <div className="flex gap-3">
        <Button size="lg" variant="primary" icon={<RotateCw />} onClick={retry}>
          Retry
        </Button>
        <Button size="lg" icon={<RefreshCw />} onClick={() => location.reload()}>
          Reload page
        </Button>
      </div>
    </div>
  );
