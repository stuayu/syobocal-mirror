import { expect, test } from 'vitest';
import { episodeRows, notices, slotOf, stationRuns } from '../src/lib/summary';
import type { ApiProgram } from '../src/lib/types';

const program = (ch_id: number, start: string, count: number | null, flag = 0): ApiProgram =>
  ({ pid: `${ch_id}${start}`, tid: 1, title: 't', ch_id, start, end: start, count, subtitle: null, comment: '', flag, offset: 0, cat: 1 });

const list = [
  program(4, '2023-09-24T15:00:00+09:00', null),
  program(4, '2023-10-13T23:00:00+09:00', 2),
  program(4, '2023-10-20T23:00:00+09:00', 3),
  program(4, '2023-10-27T23:30:00+09:00', 4),
  program(9, '2023-10-15T01:00:00+09:00', 2),
  program(4, '2024-01-05T10:00:00+09:00', 2, 8),
];

test('放送日は 5 時で切り替わる', () => expect(slotOf(Date.parse('2023-10-15T01:00:00+09:00'))).toBe('土 25:00'));

test('局ごとに、多い放送枠と話数の範囲を出し、再放送は分ける', () => {
  const runs = stationRuns(list);
  expect(runs.map((r) => [r.ch_id, r.rerun, r.slot, r.from, r.to, r.total])).toEqual([
    [4, false, '金 23:00', 2, 4, 3], [9, false, '土 25:00', 2, 2, 1], [4, true, '金 10:00', 2, 2, 1],
  ]);
});

test('話数ごとに最初の局と局数を出す', () => {
  const rows = episodeRows([{ count: 1, subtitle: 'はじまり' }, { count: 2, subtitle: 'つぎ' }], list);
  expect(rows.map((r) => [r.count, r.subtitle, r.ch_id, r.stations])).toEqual([[1, 'はじまり', undefined, 0], [2, 'つぎ', 4, 2], [3, '', 4, 1], [4, '', 4, 1]]);
});

test('繰り下げと、まとめたコメントを新しい順に出す。重要なものは先', () => {
  const at = (start: string, comment: string, offset = 0) => ({ ...program(4, start, 1), comment, offset });
  const { shifted, notes } = notices([
    at('2023-10-01T00:00:00+09:00', '!野球延長', 1800),
    at('2023-10-08T00:00:00+09:00', '配信あり'),
    at('2023-10-15T00:00:00+09:00', '配信あり'),
    at('2023-10-22T00:00:00+09:00', 'https://example.com/'),
  ]);
  expect(shifted.map((p) => p.offset)).toEqual([1800]);
  expect(notes.map((n) => [n.text, n.important, n.total, n.latest.start.slice(0, 10)])).toEqual([
    ['野球延長', true, 1, '2023-10-01'], ['配信あり', false, 2, '2023-10-15'],
  ]);
});
