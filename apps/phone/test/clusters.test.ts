import { describe, expect, it } from 'vitest';
import { fakeLink } from '#test/fakeLink.ts';
import { Clusters, saidBy } from '#src/clusters.ts';

const home = { id: 'a', name: 'Home', picked: true };
const work = { id: 'b', name: 'Work', picked: false };

describe('the joined clusters', () => {
  it('asks iOS for notices once a cluster is joined, by a link or an invite, and not when the join fails', async () => {
    const link = fakeLink();
    let asked = 0;
    link.askNotices = () => {
      asked++;
      return Promise.resolve('granted' as const);
    };
    const clusters = new Clusters(link);
    await clusters.join('handline://pair?code=1');
    await clusters.inviteJoin('https://handline.dev/join/t', 'Mina');
    expect(asked).toBe(2);
    link.join = () => Promise.reject(new Error('spent'));
    await expect(clusters.join('handline://pair?code=2')).rejects.toThrow();
    expect(asked).toBe(2);
  });

  it('keeps the list it read when the Keychain cannot be read, and never takes that for none joined', async () => {
    const link = fakeLink();
    const clusters = new Clusters(link);
    link.clusters = () => Promise.reject(new Error('locked'));
    await clusters.read();
    expect(clusters.state).toMatchObject({ list: null, unreadable: true });
    link.list = [home];
    link.clusters = () => Promise.resolve(JSON.stringify(link.list));
    await clusters.read();
    expect(clusters.state).toMatchObject({ list: [home], unreadable: false });
  });

  it('says a removal and shows the cluster picked next, until another join', async () => {
    const link = fakeLink();
    link.list = [home, work];
    const clusters = new Clusters(link);
    await clusters.read();
    link.list = [{ ...work, picked: true }];
    link.emit('removed', { cluster: 'a', name: 'Home' });
    await expect.poll(() => clusters.state.list).toEqual([{ ...work, picked: true }]);
    expect(clusters.state.removed).toEqual({ name: 'Home' });
    await clusters.join(' handline://pair?code=1 ');
    expect(link.joined).toEqual(['handline://pair?code=1']);
    expect(clusters.state.removed).toBeNull();
  });

  it('joins by an invite as the name given, and shows the cluster it joined', async () => {
    const link = fakeLink();
    const clusters = new Clusters(link);
    link.list = [home];
    await clusters.inviteJoin(' https://handline.dev/join/t ', ' Mina ');
    expect(link.joined).toEqual(['https://handline.dev/join/t as Mina']);
    expect(clusters.state.list).toEqual([home]);
  });

  it('reads the list again after a leave that failed', async () => {
    const link = fakeLink();
    link.list = [home];
    const clusters = new Clusters(link);
    link.leave = () => Promise.reject(new Error('no'));
    await expect(clusters.leave('a')).rejects.toThrow('no');
    expect(clusters.state.list).toEqual([home]);
  });

  it('keeps only what Go said of a failed call', () => {
    expect(saidBy(new Error("Calling the 'join' function has failed\n→ Caused by: the code is spent"))).toBe('the code is spent');
    expect(saidBy('plain')).toBe('plain');
  });
});
