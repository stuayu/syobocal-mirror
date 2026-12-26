// 番組を画面に出すための値。
import type { ChannelInfo, Program, Selection } from './types';

/** 本家の記法。「^」で始まるサブタイトルは、「^」を除いて番組名として扱う (特番など)。 */
export function readable<T extends { title: string | null; subtitle: string | null; special?: boolean }>(program: T): T {
  if (!program.subtitle?.startsWith('^')) return program;
  return { ...program, title: program.subtitle.slice(1), subtitle: null, special: true };
}

export const titleOf = (program: Program) => program.title || `TID ${program.tid}`;
export const programKey = (program: Program) => `${program.pid} ${program.ch_id}`;
export const two = (n: number) => String(n).padStart(2, '0');

export function selectionOf(program: Program, channel?: ChannelInfo): Selection {
  return {
    key: programKey(program), tid: program.tid, count: program.count, flag: program.flag ?? 0, title: titleOf(program), channel: channel?.name ?? '',
    start: program.start, end: program.end, offset: program.offset ?? 0, time: '',
    relayed: program.relayed ? program.relay : undefined, annict: program.annict,
    sub: [program.count ? `第${program.count}回` : '', program.subtitle ?? ''].filter(Boolean).join(' '),
    note: program.comment ?? '',
  };
}
