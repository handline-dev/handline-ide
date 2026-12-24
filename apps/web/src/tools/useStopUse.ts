// The person takes an agent's use of a screen back (the pill's x): the pill then says so for two seconds, with Undo, and fades.
import { useWrite } from '@handline/app-data';
import type { ScreenSource } from '@handline/client';
import { useEffect, useState } from 'react';
import { uuid } from '#src/ui/uuid.ts';

const SHOWN_MS = 2000;

export function useStopUse(agent: string, source: ScreenSource) {
  const write = useWrite('screen.stop', agent);
  const [stopped, setStopped] = useState(false);
  useEffect(() => {
    if (!stopped) return;
    const t = setTimeout(() => setStopped(false), SHOWN_MS);
    return () => clearTimeout(t);
  }, [stopped]);
  return {
    stopped,
    stop: () => void write.mutateAsync({ agent, source, request_id: uuid() }).then(() => setStopped(true)),
    undo: () => void write.mutateAsync({ agent, source, undo: true, request_id: uuid() }).then(() => setStopped(false)),
  };
}
