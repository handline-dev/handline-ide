import { useIsFocused, useNavigation, type StaticScreenProps } from '@react-navigation/native';
import { FlashList, type FlashListRef } from '@shopify/flash-list';
import { useEffect, useLayoutEffect, useMemo, useRef, useState, type ReactNode } from 'react';
import {
  ActivityIndicator,
  Keyboard,
  StyleSheet,
  View,
  type TextInputInstance,
  type NativeScrollEvent,
  type NativeSyntheticEvent,
} from 'react-native';
import { footShownOf } from '@handline/app-core/agents';
import { drawsNothing, VERBS, type ChatRow } from '@handline/app-core/chat';
import { previewText } from '@handline/app-core/shared';
import {
  useAgentDetail,
  useChat,
  useChatActions,
  useChatReadMarks,
  useChatRows,
  useDirectory,
  useDirectoryReady,
  useUnreadStart,
  useNameOf,
  usePromptAnswer,
  useTagOf,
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
import { LiveLine } from '#src/chat/Steps.tsx';
import { UnreadLine } from '#src/chat/UnreadLine.tsx';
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
/** How far from the newest line, in points, still counts as reading it. */
const NEAR = 120;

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
  const tag = useTagOf()(agent);
  const named = useDirectoryReady();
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
          <PromptBar p={prompt} a={a} name={tag} />
        )
      }
      barUp={shown === 'stop'}
      placeholder={prompt.kind === 'permission' ? undefined : named ? `Answer ${tag}…` : 'Answer…'}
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
  const name = useTagOf()(agent);
  const nameOf = useNameOf();
  const named = useDirectoryReady();
  const dir = useDirectory();
  const theme = useTheme();
  // The message the next one answers, picked by Reference: kept like the unsent words when the chat is left.
  const [reply, setReply] = useKept<Reply | null>(`reply:${agent}`, null);
  const field = useRef<TextInputInstance>(null);
  useChatReadMarks(agent, chat, { focused: useIsFocused() });
  const unread = useUnreadStart(agent, chat);
  const list = useRef<FlashListRef<ChatRow>>(null);
  const near = useRef(true);
  // The list follows new content only while the person is at its end: its own autoscroll is off once they have scrolled up by hand.
  const [following, setFollowing] = useState(true);
  const toEnd = () => void list.current?.scrollToEnd({ animated: true });
  const down = () => {
    near.current = true;
    setFollowing(true);
    toEnd();
  };
  // Only the person's own scrolling moves their place: the keyboard makes the list shorter, and one read at its end stays there.
  const byHand = useRef(false);
  useEffect(() => {
    const on = [
      Keyboard.addListener('keyboardWillShow', () => (byHand.current = false)),
      Keyboard.addListener('keyboardDidShow', () => near.current && toEnd()),
    ];
    return () => on.forEach((x) => x.remove());
  }, []);
  const [opened, setOpened] = useState(false);
  const rows = (lines.earlier && !opened ? lines.rows.slice(lines.earlier.from) : lines.rows).filter(shown);
  const live = chat.working.turn_running ? chat.working : undefined;
  const last = rows.at(-1);
  const liveRow = live && last && 'kind' in last && last.kind === 'record' ? last : null;
  const showLive = live && !liveRow && !foot && !barUp;
  // A chat with unread messages opens on its line, at the top of the view.
  const unreadAt = unread === null ? -1 : rows.findIndex((r) => !('events' in r) && r.kind === 'message' && r.id === unread);
  const landed = useRef<string | null>(null);
  const [above, setAbove] = useState(false);
  useEffect(() => {
    if (unreadAt < 0 || landed.current === agent) return;
    landed.current = agent;
    requestAnimationFrame(() => void list.current?.scrollToIndex({ index: unreadAt, viewPosition: 0, animated: false }));
  }, [unreadAt, agent]);
  const typed = new Set(
    lines.rows.flatMap((r) => ('events' in r || r.kind !== 'message' || !r.message.answers ? [] : [r.message.answers])),
  );
  const files = useMemo(() => ({ agent }), [agent]);
  const post = (text: string, attachments: string[], makeFrom?: MarkedFiles) => {
    send(text, { attachments, makeFrom, ...replyFields(reply, text) });
    setReply(null);
    near.current = true;
    setFollowing(true);
    requestAnimationFrame(toEnd);
  };
  const scrolled = ({ nativeEvent: e }: NativeSyntheticEvent<NativeScrollEvent>) => {
    setAbove(e.contentSize.height - e.contentOffset.y - e.layoutMeasurement.height >= NEAR);
    if (!byHand.current) return;
    near.current = e.contentSize.height - e.contentOffset.y - e.layoutMeasurement.height < NEAR;
    setFollowing(near.current);
    chat.holdPlace(!near.current);
  };
  const replies: Replies = {
    answer: (to) => {
      setReply(to);
      field.current?.focus();
    },
    jump: (to) => {
      const index = rowOf(rows, to);
      if (index < 0) return;
      // The person reads up there now: new lines must not pull the list back to its end.
      near.current = false;
      setFollowing(false);
      chat.holdPlace(true);
      void list.current?.scrollToIndex({ index, viewPosition: 0.5, animated: true });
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
      placeholder={(!reply && placeholder) || (named ? `Message ${name === nameOf(agent) ? name : `helper ${name}`}` : 'Message')}
      stop={live && (() => run(VERBS.interrupt))}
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
              <FlashList
                // A tap at the top of the screen is not a wish to leave the newest lines.
                scrollsToTop={false}
                ref={list}
                style={s.list}
                data={rows}
                extraData={live}
                contentContainerStyle={chatLayout.content}
                keyboardDismissMode="interactive"
                keyboardShouldPersistTaps="handled"
                maintainVisibleContentPosition={{ startRenderingFromBottom: true, autoscrollToBottomThreshold: following ? 0.2 : -1 }}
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
                        agent={agent}
                      />
                    </View>
                  </>
                )}
                onStartReached={() => chat.hasOlder && !chat.olderFailed && chat.loadOlder()}
                onScrollBeginDrag={() => (byHand.current = true)}
                scrollEventThrottle={64}
                onScroll={scrolled}
                ListHeaderComponent={
                  <>
                    {chat.loadingOlder && <ActivityIndicator style={s.older} />}
                    {lines.earlier && <EarlierTasks n={lines.earlier.count} open={opened} toggle={() => setOpened((o) => !o)} />}
                  </>
                }
                ListEmptyComponent={
                  !live && !foot ? (
                    <Txt tone="muted" style={s.none}>
                      No messages yet
                    </Txt>
                  ) : null
                }
                ListFooterComponent={
                  <>
                    {showLive && (
                      <View style={chatLayout.row}>
                        <LiveLine live={live} />
                      </View>
                    )}
                    {foot}
                  </>
                }
              />
            ) : (
              <Waiting failed={chat.status === 'error'} retry={chat.refetch}>
                <ChatShape />
              </Waiting>
            )}
            {chat.status === 'ready' && above && <LatestPill onPress={down} />}
          </FilesOf.Provider>
        </SendBox.Provider>
      </Screen>
    </DropZone>
  );
}

const s = StyleSheet.create({
  list: { flex: 1 },
  older: { paddingVertical: 12 },
  none: { textAlign: 'center', paddingVertical: 64 },
});
