import { shallowRef } from 'vue';
import { readable } from './present';
import type { ApiProgram, ChannelList, Master, Program, Slot } from './types';

export const getJSON = <T>(url: string): Promise<T> =>
  fetch(url).then((response) => (response.ok ? response.json() : Promise.reject(new Error(url))));

const KEEP = 300000;
const memo = new Map<string, { at: number; value: Promise<unknown> }>();

/** 同じ URL は 5 分は取り直さない。失敗は覚えない。 */
export function cached<T>(url: string): Promise<T> {
  const hit = memo.get(url);
  if (hit && Date.now() - hit.at < KEEP) return hit.value as Promise<T>;
  const value = getJSON<T>(url);
  value.catch(() => memo.delete(url));
  memo.set(url, { at: Date.now(), value });
  return value;
}

/** 新しいデータが来たら増える。画面はこれを見て作り直す。 */
export const revision = shallowRef(0);
let timer: ReturnType<typeof setTimeout> | undefined;

export function invalidate(url: string) {
  memo.delete(new URL(url, location.origin).pathname);
  clearTimeout(timer);
  timer = setTimeout(() => revision.value++, 200);
}

export const master = () => cached<Master>('/api/v1/master.json');
export const channelList = () => cached<ChannelList>('/api/v1/channels.json');

const parse = (p: ApiProgram): Program => ({ ...readable(p), start: Date.parse(p.start), end: Date.parse(p.end) });

export const day = (date: string) =>
  cached<{ programs: ApiProgram[] }>(`/api/v1/days/${date}.json`).then((data) => data.programs.map(parse));

export interface Slots {
  known: number[];
  programs: (Slot & { annict?: boolean; epg?: boolean })[];
  /** 番組表で予定の分かっている局。系列からの推定をしない。 */
  covered: number[];
  /** 全局を取ったとき、作品ごとの Annict が把握している地域。 */
  knownAreas?: Record<string, string[]>;
  failed?: boolean;
}

/** 地方局の放送予定 (Annict)。無くても放送表は出す。 */
export const slots = (area: string, date: string): Promise<Slots> =>
  cached<{ known_tids: number[]; covered?: number[]; known_areas?: Record<string, string[]>; programs: (Omit<Slot, 'start' | 'end'> & { start: string; end: string; source?: string })[] }>(`/ui/areas/${area}/days/${date}.json`)
    .then((data) => ({
      known: data.known_tids,
      covered: data.covered ?? [],
      knownAreas: data.known_areas,
      programs: data.programs.map(({ source, ...p }) => ({ ...p, start: Date.parse(p.start), end: Date.parse(p.end), ...(source === 'epg' ? { epg: true } : { annict: true }) })),
    }))
    .catch(() => ({ known: [], covered: [], programs: [], failed: true }));
