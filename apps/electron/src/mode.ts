// What the app keeps in a small file in its data folder, readable by this user only: the owner's machines the page found, the clusters
// this Mac joined, whether it opens at login, and whether quitting asks first. Also the link a Mac joins a cluster with and what the
// tray says about the daemon.
import fs from 'node:fs';
import { isAccountTeamId } from '#src/account-team.ts';
import path from 'node:path';
import { mismatch } from '@handline/app-core/shared';
import { noticeSettingsOf, type NoticeSettings } from '#src/notices/schedule.ts';
import { isChannel, type UpdateChannel } from '#src/update-channel.ts';
import {
  buildPairLink,
  isFingerprint,
  isLoopbackHost,
  isPrivateLinkHost,
  listenerUrl,
  parsePairLink,
  pairingOffer,
  type PairLink,
  type PairingOffer,
} from '@handline/client';

/** The master a runner Mac obeys: where it is, which certificate to trust (null: a plain door), this machine's device token there. */
export interface Master {
  host: string;
  fingerprint: string | null;
  token: string;
  device: string;
}

/** One of the owner's machines, where it serves as master: host:port and its certificate's sha256 (hex), '' for a plain door. */
export interface Door {
  addr: string;
  fp: string;
}

const MAX_DOORS = 64;
const HEX64 = /^[0-9a-f]{64}$/;
/** The doors the page handed over, when they are that: at most 64, each a host:port and a fingerprint. */
export const doorsOf = (v: unknown): Door[] | null =>
  Array.isArray(v) && v.length <= MAX_DOORS && v.every(isDoor) ? v.map((d: Door) => ({ addr: d.addr, fp: d.fp })) : null;

/** A plain door (no fingerprint) only where the link is already private: loopback or Tailscale. */
const isDoor = (d: Partial<Door> | null): d is Door => {
  if (!d || typeof d.addr !== 'string' || typeof d.fp !== 'string') return false;
  if (d.addr.length > 256 || !/:\d+$/.test(d.addr)) return false;
  return HEX64.test(d.fp) || (d.fp === '' && isPrivateLinkHost(d.addr));
};

export interface Settings {
  /** The owner's machines the page found (node.status), trusted by fingerprint so the page can join whichever is master next. */
  doors?: Door[];
  /** Open Handline at login, in the tray only. On unless turned off. */
  openAtLogin: boolean;
  /** The release channel updates come from, when the person picked one; else the one the build was made for (update-channel.ts). */
  updateChannel?: UpdateChannel;
  /** Download a found update before Update is pressed. Off unless turned on. */
  downloadAhead?: boolean;
  /** Install an update by itself while no window is open (auto-update.ts). On unless turned off. */
  autoUpdate?: boolean;
  /** Quit without asking first ("Don't show again"). */
  quietQuit?: boolean;
  /** Never ask to move the app to /Applications ("Don't ask again"). */
  keepWhereItIs?: boolean;
  /** The version "Skip this version" was pressed on: it is not offered again; a newer one is. */
  skippedVersion?: string;
  /** The clusters this Mac joined (clusters.ts): each engine's home is named by its id; the name is the one its master last gave. */
  clusters?: KeptCluster[];
  pendingAccountTeams?: string[];
  /** What this Mac does with the daemon's notices (notices/schedule.ts), kept only once the person changed one. */
  notices?: NoticeSettings;
}

export interface KeptCluster {
  id: string;
  name: string;
  /** The port its engine listens on, to serve as that cluster's master once made it. */
  port?: number;
  /** Joined by a person invite: Leave takes the person out of the cluster, not only this Mac. */
  invited?: true;
}

const ID = /^[0-9a-f]{8}$/;
const clustersOf = (v: unknown): KeptCluster[] | null =>
  Array.isArray(v)
    ? v.flatMap((c: Partial<KeptCluster> | null) =>
        c && typeof c.id === 'string' && (ID.test(c.id) || isAccountTeamId(c.id))
          ? [
              {
                id: c.id,
                name: typeof c.name === 'string' ? c.name.slice(0, 200) : '',
                ...(typeof c.port === 'number' && Number.isInteger(c.port) && c.port > 0 && c.port < 65536 ? { port: c.port } : {}),
                ...(c.invited === true ? { invited: true as const } : {}),
              },
            ]
          : [],
      )
    : null;

export class SettingsFile {
  private file: string;
  constructor(file: string) {
    this.file = file;
  }
  /** What is kept, or the defaults. */
  read(): Settings {
    let kept: Partial<Settings> = {};
    try {
      kept = JSON.parse(fs.readFileSync(this.file, 'utf8')) as Partial<Settings>;
    } catch {
      /* none yet */
    }
    const doors = doorsOf(kept.doors);
    const clusters = clustersOf(kept.clusters);
    const pending = Array.isArray(kept.pendingAccountTeams)
      ? [...new Set(kept.pendingAccountTeams.filter((id) => typeof id === 'string' && isAccountTeamId(id)))]
      : [];
    return {
      openAtLogin: kept.openAtLogin !== false,
      ...(isChannel(kept.updateChannel) ? { updateChannel: kept.updateChannel } : {}),
      ...(kept.downloadAhead === true ? { downloadAhead: true } : {}),
      ...(kept.autoUpdate === false ? { autoUpdate: false } : {}),
      ...(kept.quietQuit === true ? { quietQuit: true } : {}),
      ...(kept.keepWhereItIs === true ? { keepWhereItIs: true } : {}),
      ...(typeof kept.skippedVersion === 'string' && kept.skippedVersion ? { skippedVersion: kept.skippedVersion } : {}),
      ...(doors ? { doors } : {}),
      ...(clusters?.length ? { clusters } : {}),
      ...(pending.length ? { pendingAccountTeams: pending } : {}),
      ...(kept.notices && typeof kept.notices === 'object' ? { notices: noticeSettingsOf(kept.notices) } : {}),
    };
  }
  write(s: Settings): void {
    fs.mkdirSync(path.dirname(this.file), { recursive: true, mode: 0o700 });
    fs.writeFileSync(this.file, JSON.stringify(s), { mode: 0o600 });
  }
}

/** What the person gave for the master: the link its Connect a device shows, the `handline://pair` link the link page opens the app with,
 * or its address and the code. */
export interface OfferInput {
  link?: string;
  address?: string;
  code?: string;
  /** The person's name, for an invite link. */
  name?: string;
}

/** What a signed-in master's link adds for a device elsewhere: its public key (nk), a one-time relay ticket (tk), and the account server
 * when it is not Handline's (as). */
export interface RelayOffer {
  nk: string;
  tk: string;
  as?: string;
}

export type Offer = PairingOffer & { relay?: RelayOffer; signer?: string; more?: string[] };

export function offerFrom(i: OfferInput): Offer {
  const pair = pairFrom(i);
  return { ...offerOfPair(pair), ...(pair.signer ? { signer: pair.signer } : {}), ...(pair.more ? { more: pair.more } : {}) };
}

/** The pairing a person gave, as a link or as an address and a code; a link that is not one throws, a bad fingerprint too. */
function pairFrom(i: OfferInput): PairLink {
  const link = i.link?.trim();
  if (link) {
    const pair = parsePairLink(link);
    if (!pair) throw new Error('not a Handline connect link');
    if (!link.startsWith('handline:') && pair.fp && !isFingerprint(pair.fp))
      throw new Error("the link's certificate fingerprint is not 64 hex digits");
    return pair;
  }
  const address = i.address
    ?.trim()
    .replace(/^[a-z]+:\/\//, '')
    .replace(/\/.*$/, '');
  const code = i.code?.trim();
  if (!address || !code) throw new Error('give the connect link, or the address and the code');
  return { host: /:\d+$/.test(address) ? address : `${address}:7443`, code, fp: null };
}

/** A link without a certificate fingerprint is trusted only for a Tailscale name (pairingOffer) or, as a plain door is (isDoor),
 * this machine's loopback, where the link is already private. */
function offerOf(pair: PairLink): PairingOffer {
  if (!pair.fp && isLoopbackHost(pair.host)) return { host: pair.host, fingerprint: null, code: pair.code };
  return pairingOffer(pair);
}

/** A pairing link with the relay is good even when its address cannot be trusted directly (no fingerprint, not Tailscale): the join
 * goes over the relay, sealed to nk. Any other fault of the link still throws. */
function offerOfPair(pair: PairLink): Offer {
  const { relay } = pair;
  if (!relay) return offerOf(pair);
  try {
    return { ...offerOf(pair), relay };
  } catch (e) {
    if (!/Tailscale/.test(String(e))) throw e;
    return { host: pair.host, fingerprint: null, code: pair.code, relay };
  }
}

/** The link `hl device join` takes, from what the person gave; a bad link or an untrusted address throws its own sentence. */
export function joinLink(i: OfferInput): string {
  return buildPairLink(joinPair(i));
}

/** The same, as the link's parts. */
export function joinPair(i: OfferInput): PairLink {
  const o = offerFrom(i);
  const { host, code, fingerprint: fp, relay, signer, more } = o;
  return { host, code, fp, relay, ...(signer ? { signer } : {}), ...(more ? { more } : {}) };
}

/** The loopback door of a home's daemon at its port: a master's own, or a runner's way to its master over the relay (docs/relay.md). */
export const loopbackDoor = (port: number | string): string => `127.0.0.1:${port}`;

/** Where the window reaches the master. */
export const masterUrl = (m: Master): string => listenerUrl(m.host, { pinned: m.fingerprint !== null });

export type LinkStatus = 'connecting' | 'connected' | 'no-daemon';

/** What the tray says about the daemon the app reaches: which one (address, version) and whether it answers. */
export class Link {
  status: LinkStatus = 'connecting';
  address: string | null = null;
  version: string | null = null;
  /** The daemon's version as hello gave it, and the build the app is (build.json): when they differ the tray says so. */
  daemon: string | null = null;
  app: string | null = null;
  reason = '';
  private listeners: (() => void)[] = [];
  onChange(f: () => void): void {
    this.listeners.push(f);
  }
  set(status: LinkStatus, p: { address?: string | null; reason?: string } = {}): void {
    this.status = status;
    if (p.address !== undefined) this.address = p.address;
    this.reason = p.reason ?? '';
    for (const f of this.listeners) f();
  }
  /** 'Daemon is x, app is y' while the two are not the same build; null otherwise. */
  mismatch(): string | null {
    return mismatch(this.daemon, this.app);
  }
  /** The daemon's version: the loaded git sha its hello gives, short. */
  setVersion(daemon: string | undefined): void {
    this.version = daemon ? daemon.slice(0, 7) : null;
    this.daemon = daemon ?? null;
    for (const f of this.listeners) f();
  }
}
