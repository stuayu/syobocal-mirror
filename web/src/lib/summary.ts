// 作品の放送予定を、局ごと・話数ごとの表にまとめる。
import { clock, dayOf, delay, noteText, weekday } from './layout';
import type { ApiProgram } from './types';

const RERUN = 8;
const WEEKDAYS = '日月火水木金土';

/** 放送日の曜日と時刻。深夜は前の日の 24 時以降になる。 */
export function slotOf(start: number): string {
  const date = dayOf(start);
  const { hour, minute } = clock(start, date);
  return `${WEEKDAYS[weekday(date)]} ${String(hour).padStart(2, '0')}:${String(minute).padStart(2, '0')}`;
}

export interface StationRun {
  ch_id: number;
  rerun: boolean;
  /** 一番多い曜日と時刻。 */
  slot: string;
  first: number;
  last: number;
  from: number | null;
  to: number | null;
  total: number;
}

/** 局ごと (再放送は別の行) の放送枠と期間。早く始まった順。 */
export function stationRuns(programs: ApiProgram[]): StationRun[] {
  const groups = new Map<string, ApiProgram[]>();
  for (const p of programs) {
    const key = `${p.ch_id} ${(p.flag ?? 0) & RERUN}`;
    groups.set(key, [...(groups.get(key) ?? []), p]);
  }
  return [...groups.values()].map((all) => {
    // 直前の特番などは話数が無いので、話数のある放送があればそれを基準にする。
    const counted = all.filter((p) => p.count);
    const list = counted.length ? counted : all;
    const starts = list.map((p) => Date.parse(p.start));
    const slots = new Map<string, number>();
    for (const start of starts) slots.set(slotOf(start), (slots.get(slotOf(start)) ?? 0) + 1);
    const counts = list.flatMap((p) => (p.count ? [p.count] : []));
    return {
      ch_id: list[0].ch_id,
      rerun: Boolean((list[0].flag ?? 0) & RERUN),
      slot: [...slots].reduce((best, next) => (next[1] > best[1] ? next : best))[0],
      first: Math.min(...starts),
      last: Math.max(...starts),
      from: counts.length ? Math.min(...counts) : null,
      to: counts.length ? Math.max(...counts) : null,
      total: list.length,
    };
  }).sort((a, b) => Number(a.rerun) - Number(b.rerun) || a.first - b.first || a.ch_id - b.ch_id);
}

export interface EpisodeRow {
  count: number;
  subtitle: string;
  first?: number;
  ch_id?: number;
  stations: number;
}

/** 話数ごとのサブタイトル、最初の放送、放送した局の数。 */
export function episodeRows(subtitles: { count: number; subtitle: string }[], programs: ApiProgram[]): EpisodeRow[] {
  const rows = new Map<number, EpisodeRow & { channels: Set<number> }>();
  const row = (count: number) => {
    if (!rows.has(count)) rows.set(count, { count, subtitle: '', stations: 0, channels: new Set() });
    return rows.get(count)!;
  };
  for (const s of subtitles) row(s.count).subtitle = s.subtitle.replace(/^\^/, '');
  for (const p of programs) {
    if (!p.count) continue;
    const item = row(p.count);
    const start = Date.parse(p.start);
    if (item.first === undefined || start < item.first) Object.assign(item, { first: start, ch_id: p.ch_id });
    item.subtitle ||= (p.special ? p.title : p.subtitle) ?? '';
    item.channels.add(p.ch_id);
  }
  return [...rows.values()].sort((a, b) => a.count - b.count).map(({ channels, ...item }) => ({ ...item, stations: channels.size }));
}

export interface Note {
  text: string;
  /** 本家で「!」を付けた、重要なコメント。 */
  important: boolean;
  /** 同じ文が付いた放送のうち、一番新しいもの。 */
  latest: ApiProgram;
  total: number;
}

/** 放送ごとに変わる情報: 繰り下げ・繰り上げと、コメント (同じ文はまとめる)。 */
export function notices(programs: ApiProgram[]): { shifted: ApiProgram[]; notes: Note[] } {
  const newest = [...programs].sort((a, b) => Date.parse(b.start) - Date.parse(a.start));
  const notes = new Map<string, Note>();
  for (const p of newest) {
    const text = noteText(p.comment);
    if (!text) continue;
    const note = notes.get(text);
    if (note) note.total += 1;
    else notes.set(text, { text, important: p.comment.startsWith('!'), latest: p, total: 1 });
  }
  return {
    shifted: newest.filter((p) => delay(p.offset)),
    notes: [...notes.values()].sort((a, b) => Number(b.important) - Number(a.important)),
  };
}
