import { describe, expect, it } from 'vitest';
import { fakeLink } from '#test/fakeLink.ts';
import { transportOver } from '#src/transport.ts';

describe('the transport over the native module', () => {
  it('gives each connection its own messages, the early ones first', async () => {
    const link = fakeLink();
    const connect = transportOver(link);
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
    const t = await transportOver(link)('a');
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
    const connect = transportOver(link);
    const connecting = connect('a');
    link.emit('closed', { conn: 1, why: '' });
    await expect(connecting).rejects.toThrow('ended');
  });
});
