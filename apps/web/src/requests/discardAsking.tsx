// A Discard of requests with open work asks first, at the control that was pressed.
import { useDiscardQuestion } from '@handline/app-data';
import { Trash2 } from 'lucide-react';
import { useCallback, useRef } from 'react';
import { confirmAt } from '#src/ui/confirmAt.tsx';
import { sayRefusal } from '#src/ui/refusal.tsx';

/** What task.discard sends with the tasks: nothing when there was nothing to ask, null when the person did not go on. */
export function useDiscardAsking() {
  const ask = useDiscardQuestion();
  // The control stays live while the work is read: a second press there would ask again and close the question.
  const reading = useRef(false);
  return useCallback(
    async (anchor: HTMLElement, requests: number[]): Promise<{ confirm_request_work?: true } | null> => {
      if (!requests.length) return {};
      if (reading.current) return null;
      reading.current = true;
      try {
        const question = await ask(requests).finally(() => (reading.current = false));
        if (!question) return {};
        const yes = await confirmAt(anchor, {
          title: question.title,
          message: question.line || undefined,
          confirmText: 'Discard',
          icon: <Trash2 />,
          danger: true,
        });
        return yes ? { confirm_request_work: true } : null;
      } catch (e) {
        sayRefusal(e);
        return null;
      }
    },
    [ask],
  );
}
