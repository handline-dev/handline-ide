// The person's nav prefs (the daemon's, on every device).
import { useRef } from 'react';
import { addPin, movePin, navOf, toggleIn, togglePin } from '@handline/app-core/shared';
import { useQueryClient } from '@tanstack/react-query';
import type { NavPrefs, NavPrefsChanges, Prefs } from '@handline/client';
import { useData } from '#src/data-context.ts';
import { usePrefs } from '#src/read.ts';
import { qk } from '#src/reads.ts';
import { useWrite } from '#src/write.ts';

/** A group's entry in the person's folded sections (NavPrefs.folded), beside the workspaces' keys. */
export const groupFold = (group: number): string => `group:${group}`;

/** Whether an entry of NavPrefs.folded is a group's. */
export const isGroupFold = (key: string): boolean => key.startsWith('group:');

/** The nav prefs, the defaults until they load; nothing is sent before then, since a key is replaced whole. */
export function useNav(): {
  nav: NavPrefs;
  ready: boolean;
  change: (changes: NavPrefsChanges) => void;
  togglePin: (agent: string) => void;
  addPin: (agent: string) => void;
  movePin: (agent: string, index: number) => void;
  /** Folds or opens a section: a workspace's key, or a group's `groupFold`. */
  toggleFold: (section: string) => void;
} {
  const prefs = usePrefs();
  const qc = useQueryClient();
  const { daemon } = useData();
  const set = useWrite('prefs.set');
  const ready = prefs.data !== undefined;
  const sent = useRef<string[] | null>(null); // the pins still on their way, so two changes in one tick both count
  const change = (changes: NavPrefsChanges) => {
    if (ready) set.mutate({ changes: { nav: changes } });
  };
  const latest = () => {
    const prefs = qc.getQueryData<Prefs>(qk.prefs(daemon));
    return navOf(prefs);
  };
  const pin = (next: (pins: string[]) => string[]) => {
    if (!ready) return;
    const pins = next(sent.current ?? latest().pins);
    sent.current = pins;
    set.mutate(
      { changes: { nav: { pins } } },
      {
        onSettled: () => {
          if (sent.current === pins) sent.current = null;
        },
      },
    );
  };
  return {
    nav: navOf(prefs.data),
    ready,
    change,
    togglePin: (agent) => pin((p) => togglePin(p, agent)),
    addPin: (agent) => pin((p) => addPin(p, agent)),
    movePin: (agent, index) => pin((p) => movePin(p, agent, index)),
    // From the latest prefs, so two quick folds both count.
    toggleFold: (section) => change({ folded: toggleIn(latest().folded, section) }),
  };
}
