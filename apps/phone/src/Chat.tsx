import { useEffect, useState } from 'react';
import { KeyboardAvoidingView, Pressable, Text, TextInput, View } from 'react-native';
import { FlashList } from '@shopify/flash-list';
import { Image } from 'expo-image';
import { useChat, useChatActions } from '@handline/app-data';
import { useStore } from '@handline/app-react';
import { Link } from '../modules/handline-link';
import type { ChatMessage } from '@handline/client';
import { Markdown } from './Markdown';
import { s } from './App';

const thumbs = new Map<string, string>();

/** An attached picture: its thumbnail read once by attachment.get, drawn from a data URI (no Blob URLs here). */
function Picture({ id }: { id: string }) {
  const store = useStore();
  const [uri, setUri] = useState(thumbs.get(id) ?? null);
  useEffect(() => {
    if (uri) return;
    void store.client.call('attachment.get', { id, thumb: true }).then((r) => {
      const u = `data:${r.mime};base64,${r.data}`;
      thumbs.set(id, u);
      setUri(u);
    });
  }, [store, id, uri]);
  return <Image source={uri ? { uri } : null} style={{ width: 240, height: 180, borderRadius: 6, backgroundColor: '#eee' }} />;
}

function Line({ msg }: { msg: ChatMessage }) {
  const mine = msg.from === 'human';
  return (
    <View style={{ paddingHorizontal: 16, paddingVertical: 8, alignItems: mine ? 'flex-end' : 'flex-start' }}>
      <View style={{ maxWidth: '88%', gap: 6 }}>
        {msg.parts ? (
          msg.parts.map((p, i) => ('text' in p ? <Markdown key={i} text={p.text} /> : <Picture key={i} id={p.image.id} />))
        ) : (
          <Markdown text={msg.body} />
        )}
      </View>
    </View>
  );
}

export function Chat({ agent, back }: { agent: string; back: () => void }) {
  const chat = useChat(agent);
  const { send } = useChatActions(agent);
  const [text, setText] = useState('');
  const [frames, setFrames] = useState('Frames');
  const rows = [...chat.messages].reverse();
  return (
    <KeyboardAvoidingView style={{ flex: 1 }} behavior="padding">
      <Pressable testID="back" onPress={back}>
        <Text style={s.meta}>
          ‹ Back · {chat.status} · {chat.messages.length} lines
        </Text>
      </Pressable>
      <Pressable
        testID="frames"
        onPress={() => {
          if (frames === 'Counting') return setFrames(Link.frames());
          Link.framesStart();
          setFrames('Counting');
        }}
      >
        <Text style={s.meta}>{frames}</Text>
      </Pressable>
      <FlashList
        testID="chat"
        data={rows}
        inverted
        keyExtractor={(m) => `${m.id}`}
        renderItem={({ item }) => <Line msg={item} />}
        onEndReached={() => chat.hasOlder && chat.loadOlder()}
      />
      <View style={{ flexDirection: 'row', gap: 8, padding: 8, borderTopWidth: 0.5, borderColor: '#ddd' }}>
        <TextInput testID="compose" style={[s.input, { flex: 1 }]} value={text} onChangeText={setText} multiline placeholder="Message" />
        <Pressable
          testID="send"
          style={s.button}
          onPress={() => {
            if (text.trim()) void send(text);
            setText('');
          }}
        >
          <Text style={s.buttonText}>Send</Text>
        </Pressable>
      </View>
    </KeyboardAvoidingView>
  );
}
