import { FakeDaemon } from '#src/daemon.ts';
import { applySeeds } from '#src/seeds.ts';
import { serveWs } from '#src/serve.ts';
const d = new FakeDaemon();
applySeeds(d, 'story');
serveWs(d, 7797);
