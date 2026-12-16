import { useState } from 'react';
import { ActivityIndicator, KeyboardAvoidingView, Pressable, Text, TextInput, View } from 'react-native';
import { FlashList } from '@shopify/flash-list';
import { chatView } from '@handline/app-core/chat';
import { isPerson } from '@handline/app-core/shared';
import { useChat, useChatActions, useNameOf } from '@handline/app-data';
import { useMe } from '@handline/app-react';
import { ICON_SPEC } from '@handline/app-ui';
import type { ChatMessage } from '@handline/client';
import { TextButton } from '#src/Button.tsx';
import { Markdown } from '#src/Markdown.tsx';
import { Picture } from '#src/Picture.tsx';
import { s } from '#src/styles.ts';

type Said = { key: string; message: ChatMessage } | { key: string; reply: string };

/** What was said, oldest first: the messages and the agent's replies. */
const saidIn = (chat: ReturnType<typeof useChat>, agent: string): Said[] =>
  chatView(chat, agent).entries.flatMap((e): Said[] => {
    if (e.kind === 'message') return [{ key: `m${e.id}`, message: e.message }];
    return e.kind === 'item' && e.item.kind === 'reply' && e.item.text ? [{ key: `r${e.id}`, reply: e.item.text }] : [];
  });

function Line({ said, retry }: { said: Said; retry: (id: number) => void }) {
  const me = useMe();
  const mine = 'message' in said && isPerson(said.message.from, me);
  return (
    <View style={{ paddingHorizontal: 16, paddingVertical: 8, alignItems: mine ? 'flex-end' : 'flex-start' }}>
      <View style={[{ maxWidth: '88%', gap: 6 }, mine && s.mine]}>
        {'reply' in said ? <Markdown text={said.reply} /> : <Message msg={said.message} retry={retry} />}
      </View>
    </View>
  );
}

function Message({ msg, retry }: { msg: ChatMessage; retry: (id: number) => void }) {
  return (
    <>
      {msg.parts ? (
        msg.parts.map((p, i) => ('text' in p ? <Markdown key={i} text={p.text} /> : <Picture key={`${i}${p.image.id}`} id={p.image.id} />))
      ) : (
        <Markdown text={msg.body} />
      )}
      {msg.state === 'failed' && <TextButton label={ICON_SPEC.retry[1]} onPress={() => retry(msg.id)} />}
    </>
  );
}

/** The chat of the agent whose key is `agent`. */
export function Chat({ agent, back }: { agent: string; back: () => void }) {
  const chat = useChat(agent);
  const nameOf = useNameOf();
  const { send, retry } = useChatActions(agent);
  const [text, setText] = useState('');
  const rows = saidIn(chat, agent);
  const post = () => {
    void send(text);
    setText('');
  };
  return (
    <KeyboardAvoidingView style={s.fill} behavior="padding" keyboardVerticalOffset={60}>
      <View style={s.bar}>
        <Text style={s.name}>{nameOf(agent)}</Text>
        <TextButton label={ICON_SPEC.back[1]} onPress={back} />
      </View>
      {chat.status === 'error' && (
        <View style={s.strip}>
          <Text style={s.fail}>Did not load</Text>
          <TextButton label={ICON_SPEC.retry[1]} onPress={chat.refetch} />
        </View>
      )}
      {rows.length > 0 || chat.status !== 'loading' ? (
        <FlashList
          data={rows}
          maintainVisibleContentPosition={{ startRenderingFromBottom: true, autoscrollToBottomThreshold: 0.2 }}
          keyExtractor={(x) => x.key}
          renderItem={({ item }) => <Line said={item} retry={retry} />}
          onStartReached={() => {
            if (chat.hasOlder) chat.loadOlder();
          }}
        />
      ) : (
        <View style={s.middle}>
          <ActivityIndicator />
        </View>
      )}
      <View style={s.compose}>
        <TextInput
          accessibilityLabel="Message"
          style={[s.input, s.fill]}
          value={text}
          onChangeText={setText}
          multiline
          placeholder="Message"
        />
        <Pressable
          accessibilityRole="button"
          accessibilityLabel="Send"
          style={[s.button, !text.trim() && s.off]}
          disabled={!text.trim()}
          onPress={post}
        >
          <Text style={s.buttonText}>Send</Text>
        </Pressable>
      </View>
    </KeyboardAvoidingView>
  );
}
