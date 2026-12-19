import { describe, expect, it } from 'vitest';
import { noteRecent } from '#src/palette/store.ts';
import { read } from '#src/persist/kv.ts';

describe('palette recent', () => {
  it('records a place once, whatever row is selected in it', () => {
    noteRecent('requests/a');
    noteRecent('requests/b');
    noteRecent('task:3');
    noteRecent('requests/c');
    expect(read('palette:recent-places', [])).toEqual(['requests', 'task:3']);
  });
});
