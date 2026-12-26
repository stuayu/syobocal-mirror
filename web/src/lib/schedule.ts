// 放送表の URL と、区分の絞り込み、地方局への割り当て。
import type { Slots } from './api';
import { addDays } from './layout';
import type { ChannelInfo, Master, Program, StationEntry } from './types';

export type View = 'week' | 'hours' | 'grid' | 'list';
export const VIEWS: [View, string][] = [['week', '週間'], ['hours', '時間軸'], ['grid', '番組表'], ['list', '一覧']];

export interface State {
  view: View;
  date: string;
  area?: string;
  group?: string;
}

export function href({ view, date, area, group }: State): string {
  const scope = area ? `/areas/${area}` : '';
  if (view === 'week' || view === 'hours') return `/week/${date}${scope}${view === 'hours' ? '/time' : ''}`;
  return `/schedule/${date}${scope || (group ? `/groups/${group}` : '')}${view === 'list' ? '/list' : ''}`;
}

export const isWeek = (view: View) => view === 'week' || view === 'hours';

/** 表示に要る放送日。番組表は、前の日から続いている番組も表示する。 */
export function span(view: View, date: string): string[] {
  if (isWeek(view)) return Array.from({ length: 7 }, (_, i) => addDays(date, i));
  return view === 'grid' ? [addDays(date, -1), date] : [date];
}

/** 区分で絞る。null は絞り込みなし。 */
export function channelFilter(data: Master, { area, group }: State): Set<number | string> | null {
  if (group) return new Set(data.channels.filter((c) => String(c.ch_gid) === group).map((c) => c.id));
  if (!area) return null;
  const category = data.categories.find((c) => c.id === area);
  if (category) return new Set(category.ch_ids);
  return new Set(data.stations.filter((s) => s.area === area && s.ch_id).map((s) => s.ch_id!));
}

export const stationKey = (station: StationEntry): number | string =>
  station.ch_id && station.ch_id < 1000000 ? station.ch_id : `s${station.id}`;

export const isGround = (data: Master, area?: string): area is string =>
  Boolean(area) && area !== 'bs' && area !== 'cs' && !data.categories.some((c) => c.id === area);

export function channelMap(data: Master, area?: string): Map<number | string, ChannelInfo> {
  const map = new Map<number | string, ChannelInfo>(data.channels.map((c) => [c.id, c]));
  if (isGround(data, area)) {
    for (const station of data.stations) {
      const id = stationKey(station);
      if (station.area === area && typeof id === 'string') map.set(id, { id, name: station.name, number: station.number, logo: station.logo });
    }
  }
  return map;
}

/**
 * 地域の局に、番組表と Annict の予定を足す。予定の分からない地方局には、同じ系列で同時に流れる番組 (推定) を割り当てる。
 * 本家の予定との重複は、サーバが除いて返す。
 */
export function relayed(data: Master, area: string, programs: Program[], annict: Slots[]): Program[] {
  const inArea = data.stations.filter((s) => s.area === area);
  const locals = inArea.filter((s) => typeof stationKey(s) === 'string');
  // 同じ地域の同じ系列の局に本家の登録があれば、割り当てない (二重に出さない)。
  const own = new Map(inArea.filter((s) => typeof stationKey(s) === 'number').map((s) => [s.ch_id as number | string, s.affiliation]));
  const listed = new Set(programs.filter((p) => own.has(p.ch_id)).map((p) => `${own.get(p.ch_id)} ${p.tid} ${p.start}`));
  const known = new Set(annict.flatMap((day) => day.known));
  const registered = new Map(inArea.map((s) => [s.id, s]));
  const covered = new Set(annict.flatMap((day) => day.covered ?? []));
  const added: Program[] = [];
  // 番組表や Annict に予定がある分は、そちらを使う。
  for (const slot of annict.flatMap((day) => day.programs)) {
    const station = registered.get(slot.station);
    if (station) added.push({ ...slot, ch_id: stationKey(station), count: null, subtitle: null, comment: '' });
  }
  for (const station of locals) {
    const id = stationKey(station);
    if (covered.has(station.id)) continue;
    const seen = new Set<string>();
    for (const program of programs) {
      const key = `${program.tid} ${program.start}`;
      if (program.relay !== station.affiliation || known.has(program.tid) || seen.has(key) || listed.has(`${program.relay} ${key}`)) continue;
      // 番組表や Annict の予定がある放送は、推定で重ねない。
      if (added.some((a) => a.ch_id === id && a.tid === program.tid && Math.abs(a.start - program.start) < 1800000)) continue;
      seen.add(key);
      added.push({ ...program, ch_id: id, relayed: true, comment: '' });
    }
  }
  return added;
}
