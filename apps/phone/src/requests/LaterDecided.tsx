// The two lists of Requests that ask nothing now, each a screen of its own from the ··· menu: what was put off, and what was decided.
import { ActivityIndicator, FlatList, StyleSheet, View } from 'react-native';
import type { ReactElement } from 'react';
import Animated, { FadeIn, FadeOut, LayoutAnimationConfig } from 'react-native-reanimated';
import { turnKey } from '@handline/app-core/requests';
import { showMoreDecided, useRequests } from '@handline/app-data';
import { decidedKey, DecidedRow } from '#src/requests/Decided.tsx';
import { MacDecidedRow, macKey, useMacAsks } from '#src/requests/MacAsk.tsx';
import { OfflineRow } from '#src/requests/OfflineRow.tsx';
import { Row } from '#src/requests/Requests.tsx';
import { RequestsShape } from '#src/requests/Shapes.tsx';
import { ShareDecidedRow, useSharesDecided } from '#src/requests/ShareAsk.tsx';
import { shareKey } from '#src/requests/shareAsks.ts';
import { Button } from '#src/ui/Button.tsx';
import { Screen, Waiting } from '#src/ui/Screen.tsx';
import { Txt } from '#src/ui/Txt.tsx';

type Line = { key: string; row: ReactElement };

export function Later() {
  const { later } = useRequests();
  const lines = later.map(({ p, at }) => ({
    key: turnKey(p),
    row: p.offline_device ? <OfflineRow p={p} device={p.offline_device} off={at} /> : <Row p={p} off={at} />,
  }));
  return <Lines lines={lines} empty="Nothing for later" />;
}

export function Decided() {
  const { decided, decidedMore } = useRequests();
  const macs = useMacAsks().settled;
  const shares = useSharesDecided();
  const lines = [
    ...macs.map((a) => ({ key: macKey(a), row: <MacDecidedRow a={a} /> })),
    ...shares.map((e) => ({ key: shareKey(e.device), row: <ShareDecidedRow e={e} /> })),
    ...decided.map((d) => ({ key: decidedKey(d), row: <DecidedRow d={d} /> })),
  ];
  return <Lines lines={lines} empty="Nothing decided" foot={decidedMore ? <ShowMore /> : undefined} />;
}

function Lines({ lines, empty, foot }: { lines: Line[]; empty: string; foot?: ReactElement }) {
  const { loaded, failed, retry } = useRequests();
  if (!loaded)
    return (
      <Screen>
        <Waiting failed={failed} retry={() => void retry()}>
          <RequestsShape headed={false} />
        </Waiting>
      </Screen>
    );
  return (
    <Screen>
      <LayoutAnimationConfig skipEntering>
        <FlatList
          contentInsetAdjustmentBehavior="automatic"
          data={lines}
          keyExtractor={(x) => x.key}
          renderItem={({ item }) => (
            <Animated.View entering={FadeIn} exiting={FadeOut}>
              {item.row}
            </Animated.View>
          )}
          ListEmptyComponent={
            <Txt tone="muted" style={s.none}>
              {empty}
            </Txt>
          }
          ListFooterComponent={foot}
        />
      </LayoutAnimationConfig>
    </Screen>
  );
}

/** More of what was decided: ten at a time, under the last one. */
function ShowMore() {
  const { loadingMore } = useRequests();
  return <View style={s.more}>{loadingMore ? <ActivityIndicator /> : <Button label="Show more" onPress={showMoreDecided} />}</View>;
}

const s = StyleSheet.create({
  none: { textAlign: 'center', paddingVertical: 64 },
  more: { paddingVertical: 16 },
});
