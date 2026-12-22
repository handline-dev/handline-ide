import { describe, expect, it } from 'vitest';
import { fakeLink } from '#test/fakeLink.ts';
import { transportOver } from '#src/transport.ts';

describe('the transport over the native module', () => {
  it('gives each connection its own messages, the early ones first', async () => {
    const link = fakeLink();
    const { connect } = transportOver(link);
    const a = await connect('a');
    const b = await connect('a');
    link.emit('message', { conn: 1, data: 'one' });
    const got: string[] = [];
    b.onmessage = (m) => got.push(`b ${m}`);
    a.onmessage = (m) => got.push(`a ${m}`);
    link.emit('message', { conn: 1, data: 'two' });
    link.emit('message', { conn: 2, data: 'three' });
    expect(got).toEqual(['a one', 'a two', 'b three']);
  });

  it('says once that a connection ended, and hears nothing of it after', async () => {
    const link = fakeLink();
    const t = await transportOver(link).connect('a');
    let ends = 0;
    t.onclose = () => ends++;
    t.onmessage = () => expect.unreachable();
    link.emit('closed', { conn: 1, why: '' });
    link.emit('closed', { conn: 1, why: '' });
    link.emit('message', { conn: 1, data: 'late' });
    expect(ends).toBe(1);
  });

  it('fails a connect whose connection ended before it answered', async () => {
    const link = fakeLink();
    const { connect, snapshot } = transportOver(link);
    const connecting = connect('a');
    link.emit('closed', { conn: 1, why: '' });
    await expect(connecting).rejects.toThrow('ended');
    expect(snapshot()).toBeNull();
  });

  it('reports the route of each new link and clears it when that link ends', async () => {
    const link = fakeLink();
    const { connect, snapshot, subscribe } = transportOver(link);
    const seen: (string | null)[] = [];
    subscribe(() => seen.push(snapshot()?.way ?? null));

    await connect('a');
    link.emit('closed', { conn: 1, why: '' });
    link.way = 'relay';
    const relay = await connect('a');
    link.way = 'direct';
    const direct = await connect('b');
    relay.close();
    link.emit('closed', { conn: 2, why: '' });
    expect(snapshot()).toEqual({ conn: 3, cluster: 'b', way: 'direct' });
    direct.close();
    expect(seen).toEqual(['direct', null, 'relay', 'direct', null]);
  });

  it('keeps an abandoned attempt from publishing its route', async () => {
    const link = fakeLink();
    const { connect, snapshot } = transportOver(link);
    const controller = new AbortController();
    const pending = connect('a', controller.signal);
    controller.abort();
    const abandoned = await pending;
    expect(snapshot()).toBeNull();
    abandoned.close();
  });

  it('ignores a dial that answers after its replacement', async () => {
    const link = fakeLink();
    const nativeConnect = link.connect;
    let finishFirst!: () => void;
    const delay = new Promise<void>((resolve) => {
      finishFirst = resolve;
    });
    link.connect = async () => {
      const connection = await nativeConnect();
      if (connection.conn === 1) await delay;
      return connection;
    };
    const { connect, snapshot } = transportOver(link);
    const first = connect('a');
    link.way = 'relay';
    await connect('b');
    finishFirst();
    (await first).close();
    expect(snapshot()).toEqual({ conn: 2, cluster: 'b', way: 'relay' });
  });
});
