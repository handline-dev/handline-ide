// Alerts the founder dismissed, gone from the view at once while the daemon is asked; a refusal brings them back.
import { createContext, useCallback, useContext, useMemo, useState, type ReactNode } from 'react';

type Gone = { gone: ReadonlySet<string>; hide: (keys: string[]) => void; show: (keys: string[]) => void };

const Ctx = createContext<Gone>({ gone: new Set(), hide: () => {}, show: () => {} });

export const goneKey = (cluster: string, id: string) => `${cluster}/${id}`;

export function useGoneState(): Gone {
  const [gone, setGone] = useState<ReadonlySet<string>>(new Set());
  const hide = useCallback((keys: string[]) => setGone((s) => new Set([...s, ...keys])), []);
  const show = useCallback(
    (keys: string[]) => setGone((s) => (keys.some((k) => s.has(k)) ? new Set([...s].filter((k) => !keys.includes(k))) : s)),
    [],
  );
  return useMemo(() => ({ gone, hide, show }), [gone, hide, show]);
}

export const GoneAlerts = ({ value, children }: { value: Gone; children: ReactNode }) => (
  <Ctx.Provider value={value}>{children}</Ctx.Provider>
);

export const useGoneAlerts = () => useContext(Ctx);
