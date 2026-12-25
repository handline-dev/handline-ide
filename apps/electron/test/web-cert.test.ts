import { test } from 'node:test';
import assert from 'node:assert/strict';
import { EventEmitter } from 'node:events';
import type { App, WebContents } from 'electron';
import { noClientCertificate } from '#src/web-cert.ts';

test("a site's request for a client certificate is answered with none, from a web tab's page or from no page; the app's own is left alone", () => {
  const app = new EventEmitter();
  const window = { id: 1 } as WebContents;
  noClientCertificate(app as unknown as App, (page) => page === window);
  const ask = (page: WebContents | null) => {
    const said = { prevented: false, answers: [] as unknown[][] };
    const e = { preventDefault: () => void (said.prevented = true) };
    app.emit('select-client-certificate', e, page, 'https://example.com/', [{ subjectName: 'me' }], (...a: unknown[]) =>
      said.answers.push(a),
    );
    return said;
  };
  assert.deepEqual(ask({ id: 2 } as WebContents), { prevented: true, answers: [[]] });
  assert.deepEqual(ask(null), { prevented: true, answers: [[]] });
  assert.deepEqual(ask(window), { prevented: false, answers: [] });
});
