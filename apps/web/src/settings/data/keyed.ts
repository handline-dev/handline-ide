// A call to the app's shell that names what it does: `pending` is a key in flight (its row dims); the promise rejects with the refusal as a sentence.
import { why } from '@handline/app-data';
import { useCallback, useState } from 'react';

export function useKeyed() {
  const [flying, setFlying] = useState<string[]>([]);
  const run = useCallback(async <T>(key: string, call: () => Promise<T>): Promise<T> => {
    setFlying((f) => [...f, key]);
    try {
      return await call();
    } catch (e) {
      throw why(e);
    } finally {
      setFlying((f) => f.filter((_, i) => i !== f.indexOf(key)));
    }
  }, []);
  return { pending: flying.at(-1) ?? null, run };
}
