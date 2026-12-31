import { useIsFocused, useNavigation, type StaticScreenProps } from '@react-navigation/native';
import { FlashList, type FlashListRef } from '@shopify/flash-list';
import { useEffect, useLayoutEffect, useMemo, useRef, useState, type ContextType, type ReactNode } from 'react';
import { ActivityIndicator, StyleSheet, View, type TextInputInstance } from 'react-native';
import { footShownOf } from '@handline/app-core/agents';
import { drawsNothing, VERBS, type ChatRow } from '@handline/app-core/chat';
import { previewText, summarizingLine } from '@handline/app-core/shared';
import {
  foldHolds,
  useAgentDetail,
  useAgents,
  useChat,
  useChatActions,
  useChatReadMarks,
  useChatRows,
  useDirectory,
  useUnreadStart,
  usePromptAnswer,
  useVerbRun,
} from '@handline/app-data';
import { useKept } from '@handline/app-react';
import type { Prompt } from '@handline/client';
import { CornerDownRight } from 'lucide-react-native';
import { DropZone } from '#link';
import { TasksButton } from '#src/chat/AgentTasks.tsx';
import { dropInto } from '#src/chat/pictures.ts';
import { BrowserRow } from '#src/browser/BrowserRow.tsx';
import { BarView, useAgentBar } from '#src/chat/AgentBar.tsx';
import { Composer } from '#src/chat/Composer.tsx';
import { EarlierTasks } from '#src/chat/EarlierTasks.tsx';
import { replyFields, rowOf, type Reply } from '#src/chat/reply.ts';
import { Row, rowKey } from '#src/chat/Row.tsx';
import type { Replies } from '#src/chat/Said.tsx';
import { LatestPill } from '#src/chat/LatestPill.tsx';
import { chatLayout, ChatShape } from '#src/chat/Shapes.tsx';
import { LiveLine, WaitLine } from '#src/chat/Steps.tsx';
import { FoldsOf } from '#src/chat/Unfold.tsx';
import { UnreadLine } from '#src/chat/UnreadLine.tsx';
import { RideTo, RidingScroll } from '#src/chat/RidingScroll.tsx';
import { useFollowEnd } from '#src/chat/useFollowEnd.ts';
import { useFront } from '#src/shell/front.ts';
import { ServerRow } from '#src/page/ServerRow.tsx';
import { PromptAsk, PromptBar } from '#src/requests/PromptAsk.tsx';
import { HeaderAgent } from '#src/ui/HeaderAgent.tsx';
import type { MarkedFiles } from '#src/marks/Baker.tsx';
import { SendBox } from '#src/marks/held.ts';
import { FilesOf } from '#src/ui/Markdown.tsx';
import { Screen, Waiting } from '#src/ui/Screen.tsx';
import { BoxHead } from '#src/ui/NoteBox.tsx';
import { useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

const shown = (r: ChatRow) => 'events' in r || r.kind === 'record' || !drawsNothing(r);
/** The answers of an agent that asks nothing. */
const NONE: Prompt = { id: '', agent: '', kind: 'permission', tool: null, command: null, reason: null, lines: [], options: [], since: '' };

export function Conversation({ route }: StaticScreenProps<{ agent: string }>) {
  const { agent } = route.params;
  const nav = useNavigation();
  useLayoutEffect(() => {
    nav.setOptions({
      headerTitle: () => <HeaderAgent who={agent} opens="Settings of" open={() => nav.navigate('AgentSettings', { agent })} />,
      headerRight: () => <TasksButton agent={agent} />,
    }); // the stack's options, which the app's list of screens does not type
  }, [nav, agent]);
  const prompt = useAgentDetail(agent).data?.prompt;
  const a = usePromptAnswer(agent, prompt ?? NONE);
  const state = useAgentBar(agent);
  const live = useChat(agent).working.turn_running;
  // One thing at a time over the box: a stop, else what asks the person, else a wait, else the turn.
  const shown = footShownOf({ bar: state.bar, pins: !!prompt, turn: live });
  const bar = <BarView agent={agent} state={state} />;
  // One chat whether a prompt stands or not, so its list keeps its place and its box the keyboard.
  if (!prompt) return <Talk agent={agent} answer={state.bar ? bar : undefined} barUp={!!state.bar} />;
  const ask = (
    <View style={chatLayout.row}>
      <PromptAsk p={prompt} a={a} />
    </View>
  );
  return (
    <Talk
      agent={agent}
      foot={ask}
      // A question's own words go in the chat's box, which answers it: the bar keeps Allow and Deny, and a several-choice Submit.
      answer={
        shown === 'stop' || shown === 'wait' ? (
          bar
        ) : prompt.kind === 'question' && !prompt.multi ? undefined : (
          <PromptBar p={prompt} a={a} />
        )
      }
      barUp={shown === 'stop'}
      placeholder={prompt.kind === 'permission' ? undefined : 'Answer'}
    />
  );
}

/** `answer`, the prompt's buttons or the login the agent waits for, stands above the box; `placeholder` names the box while it answers a question. */
function Talk({
  agent,
  foot,
  answer,
  placeholder,
  barUp = false,
}: {
  agent: string;
  foot?: ReactNode;
  answer?: ReactNode;
  placeholder?: string;
  /** A bar stands over the box: the turn's own line stays away. */
  barUp?: boolean;
}) {
  const chat = useChat(agent);
  const lines = useChatRows({ ...chat, older: chat.hasOlder }, agent);
  const { send, retry, discard, sendNow, cancel } = useChatActions(agent);
  const run = useVerbRun(agent);
  const dir = useDirectory();
  const theme = useTheme();
  // The message the next one answers, picked by Reference: kept like the unsent words when the chat is left.
  const [reply, setReply] = useKept<Reply | null>(`reply:${agent}`, null);
  const field = useRef<TextInputInstance>(null);
  const { front, returns } = useFront();
  // What comes while the app is away is not read: coming back opens the chat on it.
  useChatReadMarks(agent, chat, { focused: useIsFocused() && front });
  const { start: unread, last: unreadTo } = useUnreadStart(agent, chat, returns);
  const list = useRef<FlashListRef<ChatRow>>(null);
  // The fold of earlier tasks opens by itself when what is unread starts in it.
  const [byHand, setOpened] = useState<boolean>();
  const opened = byHand ?? foldHolds(lines, unread);
  const rows = (lines.earlier && !opened ? lines.rows.slice(lines.earlier.from) : lines.rows).filter(shown);
  // A conversation being summarized takes the turn's line.
  const summarizing = summarizingLine(useAgents().data?.agents.find((a) => a.key === agent)?.handoff);
  const live = chat.working.turn_running && !summarizing ? chat.working : undefined;
  const last = rows.at(-1);
  const end = useFollowEnd(list, { newest: last && rowKey(last), hold: chat.holdPlace });
  const [unfolded, setUnfolded] = useState<ReadonlySet<string>>(new Set());
  const folds = {
    open: unfolded,
    toggle: (id: string) => {
      const next = new Set(unfolded);
      if (!next.delete(id)) {
        next.add(id);
        end.unfolding();
      }
      setUnfolded(next);
    },
  };
  const liveRow = live && last && 'kind' in last && last.kind === 'record' ? last : null;
  const showLive = live && !liveRow && !foot && !barUp;
  const showSummarizing = summarizing && !foot && !barUp;
  // A chat with unread messages opens on its line, at the top of the view.
  const unreadAt = unread === null ? -1 : rows.findIndex((r) => !('events' in r) && r.kind === 'message' && r.id === unread);
  // The app may still be catching up: until the person moves the list, more unread messages under the line bring it up to the top.
  const landed = useRef<{ on: number | null; to: number }>({ on: null, to: 0 });
  useEffect(() => end.visit(), [returns]); // eslint-disable-line react-hooks/exhaustive-deps
  useEffect(() => {
    const { on, to } = landed.current;
    if (unreadAt < 0 || (on === unread && to === unreadTo)) return;
    landed.current = { on: unread, to: unreadTo };
    if (end.moved()) return;
    end.toLine(unreadAt, { viewPosition: 0, animated: false });
  }, [unreadAt, unread, unreadTo, end]);
  const typed = new Set(
    lines.rows.flatMap((r) => ('events' in r || r.kind !== 'message' || !r.message.answers ? [] : [r.message.answers])),
  );
  const files = useMemo(() => ({ agent }), [agent]);
  const post = (text: string, attachments: string[], makeFrom?: MarkedFiles) => {
    send(text, { attachments, makeFrom, ...replyFields(reply, text) });
    setReply(null);
    requestAnimationFrame(end.toEnd);
  };
  const replies: Replies = {
    answer: (to) => {
      setReply(to);
      field.current?.focus();
    },
    jump: (to) => {
      const index = rowOf(rows, to);
      if (index < 0) return;
      end.takeOver();
      end.toLine(index, { viewPosition: 0.5, animated: true });
    },
  };
  const box = (
    <Composer
      box={agent}
      field={field}
      above={
        reply && (
          <BoxHead
            icon={<CornerDownRight size={16} color={theme.muted} />}
            label={`Replying to: ${previewText(dir, reply.text) || 'An earlier message'}`}
            close={() => setReply(null)}
          />
        )
      }
      // A reply is a message the agent gets, not the answer to its question.
      placeholder={(!reply && placeholder) || 'Message'}
      stop={chat.working.turn_running ? () => run(VERBS.interrupt) : undefined}
      onSend={(text, pictures) => post(text, pictures)}
      onSendMarked={post}
    />
  );
  return (
    <DropZone style={s.list} onDrop={(e) => dropInto(agent, e.nativeEvent.files)}>
      <Screen
        bar={
          <>
            {answer}
            <BrowserRow agent={agent} source="browser" />
            <BrowserRow agent={agent} source="sim" />
            {box}
          </>
        }
      >
        <SendBox.Provider value={agent}>
          <FilesOf.Provider value={files}>
            <ServerRow agent={agent} />
            {chat.status === 'ready' ? (
              <ForLines folds={folds} rideTo={end.rideTo}>
                <FlashList
                  // A tap at the top of the screen is not a wish to leave the newest lines.
                  scrollsToTop={false}
                  renderScrollComponent={RidingScroll}
                  ref={list}
                  style={s.list}
                  data={rows}
                  extraData={live}
                  contentContainerStyle={chatLayout.content}
                  keyboardDismissMode="interactive"
                  keyboardShouldPersistTaps="handled"
                  maintainVisibleContentPosition={{ startRenderingFromBottom: true }}
                  // Without it the list goes to its last line once more just after it is drawn, over the jump to the unread one.
                  initialScrollIndex={unreadAt < 0 ? undefined : unreadAt}
                  keyExtractor={rowKey}
                  getItemType={(r) => ('events' in r ? 'card' : r.kind)}
                  renderItem={({ item, index }) => (
                    <>
                      {index === unreadAt && <UnreadLine />}
                      <View style={chatLayout.row}>
                        <Row
                          r={item}
                          lines={lines}
                          live={item === liveRow ? live : undefined}
                          resend={{ retry, discard, sendNow, cancel }}
                          replies={replies}
                          typed={typed}
                        />
                      </View>
                    </>
                  )}
                  onStartReached={() => chat.hasOlder && !chat.olderFailed && chat.loadOlder()}
                  scrollEventThrottle={64}
                  {...end.listProps}
                  ListHeaderComponent={
                    <>
                      {chat.loadingOlder && <ActivityIndicator style={s.older} />}
                      {lines.earlier && <EarlierTasks n={lines.earlier.count} open={opened} toggle={() => setOpened(!opened)} />}
                    </>
                  }
                  ListEmptyComponent={
                    !live && !summarizing && !foot ? (
                      <Txt tone="muted" style={s.none}>
                        No messages yet
                      </Txt>
                    ) : null
                  }
                  ListFooterComponent={
                    <>
                      {showSummarizing && (
                        <View style={chatLayout.row}>
                          <WaitLine words={summarizing} />
                        </View>
                      )}
                      {showLive && (
                        <View style={chatLayout.row}>
                          <LiveLine live={live} />
                        </View>
                      )}
                      {foot}
                    </>
                  }
                />
              </ForLines>
            ) : (
              <Waiting failed={chat.status === 'error'} retry={chat.refetch}>
                <ChatShape />
              </Waiting>
            )}
            {chat.status === 'ready' && end.far && <LatestPill onPress={end.toEnd} />}
          </FilesOf.Provider>
        </SendBox.Provider>
      </Screen>
    </DropZone>
  );
}

/** What the chat's list and its lines read from the chat. */
function ForLines({
  folds,
  rideTo,
  children,
}: {
  folds: ContextType<typeof FoldsOf>;
  rideTo: ContextType<typeof RideTo>;
  children: ReactNode;
}) {
  return (
    <FoldsOf.Provider value={folds}>
      <RideTo.Provider value={rideTo}>{children}</RideTo.Provider>
    </FoldsOf.Provider>
  );
}

const s = StyleSheet.create({
  list: { flex: 1 },
  older: { paddingVertical: 12 },
  none: { textAlign: 'center', paddingVertical: 64 },
});
