import { useEffect, useState } from 'react';
import { AppState } from 'react-native';

/** Whether the app is in front, and how many times it has come back there. Control Center or a notice pulled over it is not leaving. */
export function useFront(): { front: boolean; returns: number } {
  const [at, setAt] = useState({ front: AppState.currentState !== 'background', returns: 0 });
  useEffect(() => {
    const sub = AppState.addEventListener('change', (now) => {
      if (now === 'background') setAt((was) => ({ ...was, front: false }));
      if (now === 'active') setAt((was) => (was.front ? was : { front: true, returns: was.returns + 1 }));
    });
    return () => sub.remove();
  }, []);
  return at;
}
