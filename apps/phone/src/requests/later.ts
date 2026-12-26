// Later on the phone: put a Requests row, or a task's rows, off until a time, with the Mac's own choices and words.
import { ActionSheetIOS } from 'react-native';
import { laterChoices, laterKey, laterPress } from '@handline/app-core/requests';
import type { LaterAt } from '@handline/app-core/shared';
import { useRequests, useWrite, why } from '@handline/app-data';
import type { RequestsViewRow } from '@handline/client';
import { notice } from '#src/ui/toasts.ts';
import type { MenuAction } from '@expo/ui/community/menu';

/** The time that brings a row back now. */
const NOW = new Date(0).toISOString();

/** Puts each key off until `until`; the lists move before the daemon's answer. */
export function usePutOff() {
  const prefs = useWrite('prefs.set');
  return (keys: string[], until: string) => {
    for (const key of keys) prefs.mutate({ changes: { nav: { later: { [key]: { until } } } } }, { onError: (e) => notice(why(e)) });
  };
}

/** The key of a row that can be put off, null for one that cannot (a proposal, a question, a Mac permission). */
export const laterKeyOf = (p: RequestsViewRow) => laterKey(p);

/** One press of the row's action: 09:00 on the third day. */
export const pressUntil = () => laterPress(Date.now()).until;

const words = (c: { label: string; means: string }) => `${c.label}   ${c.means}`;

/** The native menu of a long press: each choice with its time; Now only on a row already put off. */
export function showLaterMenu(opts: { off: boolean; put: (until: string) => void }) {
  const choices = laterChoices(Date.now());
  const options = [...(opts.off ? ['Now'] : []), ...choices.map(words), 'Cancel'];
  ActionSheetIOS.showActionSheetWithOptions({ title: 'Later', options, cancelButtonIndex: options.length - 1 }, (i) => {
    const at = opts.off ? i - 1 : i;
    if (opts.off && i === 0) opts.put(NOW);
    else if (choices[at]) opts.put(choices[at].until);
  });
}

/** The same choices as the task menu's submenu: ids are the time they mean. */
export function laterActions(off: boolean): MenuAction[] {
  const choices = laterChoices(Date.now());
  return [
    ...(off ? [{ id: `later:${NOW}`, title: 'Now' }] : []),
    ...choices.map((c) => ({ id: `later:${c.until}`, title: `${c.label}\n${c.means}` })),
  ];
}

/** Later for one task: null when none of its rows can be put off; `state` reads "Later · Dec 20" while it is put off. */
export function useTaskLater(task: number) {
  const r = useRequests();
  const put = usePutOff();
  const mine = (p: RequestsViewRow) => (p.task === task && p.source !== 'machine' ? laterKey(p) : null);
  const waiting = r.turn.flatMap((p) => mine(p) ?? []);
  const off = r.later.filter((l) => mine(l.p));
  const keys = [...waiting, ...off.flatMap((l) => mine(l.p) ?? [])];
  if (!keys.length) return null;
  const at: LaterAt | undefined = waiting.length ? undefined : off[0]?.at;
  return { off: !!at && !waiting.length, put: (until: string) => put(keys, until) };
}
