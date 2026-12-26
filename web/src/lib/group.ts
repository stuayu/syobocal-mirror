import type { Program } from './types';

export interface Grouped { program: Program; others: Program[]; more: number }

/** 代表のほかに同じ放送を流す局の数。 */
const count = (program: Program, others: Program[]) => others.length + (program.locals?.length ?? 0);

/** 同じ作品・回・開始時刻の放送 (全国ネットの同時放送) を 1 件にまとめる。順番は最初に出た位置。 */
export function groupSimultaneous(programs: Program[]): Grouped[] {
  // 特番は同じ作品番号を使い回すので、番組名でも分ける。
  const slot = (p: Program) => `${p.tid} ${p.start}${p.special ? ` ${p.title}` : ''}`;
  const counts = new Map<string, Set<number>>();
  for (const program of programs) {
    if (program.count === null) continue;
    const set = counts.get(slot(program));
    if (set) set.add(program.count);
    else counts.set(slot(program), new Set([program.count]));
  }
  // 番組表などの予定は回が分からない。同じ時刻の回が 1 つだけなら、そこへ入れる。
  const groups = new Map<string, Program[]>();
  for (const program of programs) {
    const key = slot(program);
    const id = (counts.get(key)?.size ?? 0) > 1 ? `${key} ${program.count}` : key;
    const list = groups.get(id);
    if (list) list.push(program);
    else groups.set(id, [program]);
  }
  return [...groups.values()].map((list) => {
    // 代表は、本家に登録のある局の放送を優先する。
    const program = list.find((p) => typeof p.ch_id === 'number' && !p.relayed && !p.annict && !p.epg) ?? list[0];
    const others = list.filter((p) => p !== program);
    const relay = list.find((p) => p.locals);
    return { program, others, more: count({ ...program, locals: relay?.locals }, others) };
  });
}
