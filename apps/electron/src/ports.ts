import { spawnSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';

/** The ports this app's data folder serves on: the daemon's listener and the page. */
export type Ports = { listen: number; web: number };

const FIRST: Ports = { listen: 7443, web: 17443 };
/** How many ports above the first a second data folder on this Mac may take. */
const RANGE = 20;
const FILE = 'ports.json';

/** Which of `candidates` nothing listens on, in order. Ports are shared by every macOS user, so the answer comes from asking the network. */
export type Free = (candidates: number[]) => number[];

// A throwaway process tries to connect to each port on loopback and on each of this Mac's addresses: a listener on any of them answers. (A
// bind attempt would say nothing: macOS lets a wildcard bind sit beside a listener on one address.)
const PROBE = `const net=require('net');const [addrs,...rest]=process.argv.slice(1);const hosts=JSON.parse(addrs);const out=[];
const held=(host,port)=>new Promise((done)=>{const c=net.connect({host,port});const end=(v)=>{c.destroy();done(v);};
c.setTimeout(500,()=>end(false));c.once('connect',()=>end(true));c.once('error',()=>end(false));});
(async()=>{for(const p of rest.map(Number)){let taken=false;for(const h of hosts)if(await held(h,p)){taken=true;break;}if(!taken)out.push(p);}
console.log(JSON.stringify(out));})();`;

/** The probe above, run with this app's own binary as Node: the ports are decided before the window opens, so it cannot be async. */
export const freeByConnecting: Free = (candidates) => {
  const hosts = [
    '127.0.0.1',
    ...Object.values(os.networkInterfaces()).flatMap((l) => (l ?? []).filter((i) => i.family === 'IPv4').map((i) => i.address)),
  ];
  const r = spawnSync(process.execPath, ['-e', PROBE, JSON.stringify(hosts), ...candidates.map(String)], {
    env: { ...process.env, ELECTRON_RUN_AS_NODE: '1' },
    encoding: 'utf8',
    timeout: 20000,
  });
  try {
    const out: unknown = JSON.parse(r.stdout);
    return Array.isArray(out) ? out.filter((p): p is number => typeof p === 'number') : candidates;
  } catch {
    return candidates; // no answer: the first candidate, as before this probe
  }
};

function kept(file: string): Ports | null {
  try {
    const p = JSON.parse(fs.readFileSync(file, 'utf8')) as Partial<Ports>;
    return Number.isInteger(p.listen) && Number.isInteger(p.web) ? (p as Ports) : null;
  } catch {
    return null;
  }
}

const range = (first: number) => Array.from({ length: RANGE }, (_, i) => first + i);

/** The ports of this data folder, kept once: the first free of each range. A kept port taken now is not moved (pairings point at it). */
export function keepPorts(home: string, free: Free = freeByConnecting): Ports {
  const file = path.join(home, FILE);
  const had = kept(file);
  if (had) return had;
  if (fs.existsSync(path.join(home, 'db.sqlite'))) return keep(file, FIRST); // a folder already in use served on the first pair
  const listen = free(range(FIRST.listen))[0] ?? FIRST.listen;
  const web = free(range(FIRST.web))[0] ?? FIRST.web;
  return keep(file, { listen, web });
}

function keep(file: string, ports: Ports): Ports {
  try {
    fs.mkdirSync(path.dirname(file), { recursive: true });
    fs.writeFileSync(file, JSON.stringify(ports));
  } catch {
    /* not kept: the next start picks again */
  }
  return ports;
}
