import { expect, test } from 'vitest';
import { groupSimultaneous } from '../src/lib/group';
import { readable } from '../src/lib/present';
import type { Program } from '../src/lib/types';

const program = (pid: number, extra: Partial<Program>) => ({ pid, tid: 1, start: 0, end: 1, count: 1, ch_id: pid, ...extra }) as Program;

test('同じ作品・回・開始時刻をまとめ、本家の局を代表にする', () => {
  const list = [program(1, { ch_id: 's1', relayed: true }), program(2, {}), program(3, { start: 5 }), program(4, { count: 2 })];
  const grouped = groupSimultaneous(list);
  expect(grouped.map((g) => [g.program.pid, g.others.map((p) => p.pid)])).toEqual([[2, [1]], [3, []], [4, []]]);
});

test('回の分からない予定は、同じ時刻の回が 1 つだけならそこへまとめる', () => {
  const one = groupSimultaneous([program(1, { ch_id: 's1', count: null, epg: true }), program(2, {})]);
  expect(one.map((g) => [g.program.pid, g.others.map((p) => p.pid)])).toEqual([[2, [1]]]);
  const two = groupSimultaneous([program(1, { count: null }), program(2, {}), program(3, { count: 2 })]);
  expect(two.map((g) => g.program.pid)).toEqual([1, 2, 3]);
});

test('「^」のサブタイトルは番組名にし、同じ時刻の別の特番はまとめない', () => {
  const special = (pid: number, subtitle: string) => readable(program(pid, { count: null, title: '*一時利用*', subtitle }));
  expect(special(1, '^警視庁24時')).toMatchObject({ title: '警視庁24時', subtitle: null });
  expect(special(2, '前編')).toMatchObject({ title: '*一時利用*', subtitle: '前編' });
  const grouped = groupSimultaneous([special(1, '^特番A'), special(2, '^特番B'), special(3, '^特番A')]);
  expect(grouped.map((g) => [g.program.title, g.others.length])).toEqual([['特番A', 1], ['特番B', 0]]);
});
