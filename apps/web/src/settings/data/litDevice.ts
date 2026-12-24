// A device row lit for a moment on the Cluster page: the one that just joined.
import { useEffect } from 'react';
import { createStore } from '#src/persist/store.ts';

/** Lights the row of the device this app runs on. */
export const HERE = 'here';

const lit = createStore('');

/** Lights the row of `id` (a device id, or HERE) once it shows, as a Cmd-K jump lights its row. */
export const lightDevice = (id: string): void => lit.set(id);

/** Whether this row is the lit one; lit, it scrolls into view and goes out after a moment. */
export function useLitDevice({ id, here }: { id: string; here: boolean }): boolean {
  const on = lit.useValue();
  const mine = on !== '' && (on === id || (on === HERE && here));
  useEffect(() => {
    if (!mine) return;
    document.querySelector(`[data-device="${CSS.escape(id)}"]`)?.scrollIntoView({ block: 'center' });
    const t = setTimeout(() => lit.get() === on && lit.set(''), 1500);
    return () => clearTimeout(t);
  }, [mine, on, id]);
  return mine;
}

const loginLit = createStore('');

/** Lights the login-needs line on the page of device `id` for a moment, as Settings opens there from a finished move. */
export const lightLoginNeeds = (id: string): void => loginLit.set(id);

/** Whether the login-needs line of device `id` is lit; it goes out after a moment. */
export function useLitLoginNeeds(id: string): boolean {
  const on = loginLit.useValue();
  const mine = on !== '' && on === id;
  useEffect(() => {
    if (!mine) return;
    const t = setTimeout(() => loginLit.get() === on && loginLit.set(''), 2000);
    return () => clearTimeout(t);
  }, [mine, on]);
  return mine;
}
