// The … button of the Chats list: Newest first or By workspace, a check on the one in use.
import { Ellipsis } from 'lucide-react-native';
import { setChatOrder, useChatOrder, type ChatOrder } from '#src/chat/chatOrder.ts';
import { MenuButton } from '#src/ui/MenuButton.tsx';

const ORDERS: { id: ChatOrder; title: string }[] = [
  { id: 'newest', title: 'Newest first' },
  { id: 'workspace', title: 'By workspace' },
];

export function OrderMenu() {
  const order = useChatOrder();
  return (
    <MenuButton
      label="Order"
      icon={Ellipsis}
      onPick={(id) => setChatOrder(id as ChatOrder)}
      actions={ORDERS.map((o) => ({ id: o.id, title: o.title, state: o.id === order ? 'on' : 'off' }))}
    />
  );
}
