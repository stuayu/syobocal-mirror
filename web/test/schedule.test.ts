import { expect, test } from 'vitest';
import { regionals, relayed, withLocals } from '../src/lib/schedule';
import type { Master, Program } from '../src/lib/types';

test('番組表の予定がある放送は、系列の推定で重ねない', () => {
  const data = { stations: [{ id: 1, area: 'akita', affiliation: 'TBS', ch_id: null }] } as unknown as Master;
  const national = { pid: 1, tid: 7, ch_id: 6, start: 0, end: 1, relay: 'TBS' } as unknown as Program;
  const slot = { pid: 'e1', tid: 7, station: 1, start: 0, end: 1, epg: true };
  const list = relayed(data, 'akita', [national], [{ known: [], covered: [], programs: [slot] as never }]);
  expect(list.map((p) => p.pid)).toEqual(['e1']);
});

test('全局の表示では、同時に流す地方局を数え、別の時刻や別の番組の局は数えない', () => {
  const station = (id: number, ch_id: number | null, area: string) => ({ id, ch_id, area, name: `局${id}`, affiliation: 'TBS' });
  const data = { stations: [station(1, 6, 'kanto'), station(2, null, 'akita'), station(3, null, 'niigata'), station(4, null, 'miyagi'), station(5, null, 'nagano'), station(6, null, 'oita')] } as unknown as Master;
  const national = { pid: 1, tid: 7, ch_id: 6, start: 0, relay: 'TBS' } as unknown as Program;
  const slot = (id: number, tid: number, start: number) => ({ pid: `e${id}`, tid, station: id, start }) as never;
  const day = { known: [], covered: [3, 4, 5], knownAreas: { 7: ['oita'] }, programs: [slot(3, 7, 0), slot(4, 7, 3600000), slot(5, 9, 0)] };
  const [result] = withLocals(data, [national], [day]);
  // 2: 予定が分からないので推定、3: 番組表で確認。4 は別の時刻、5 は別の番組、6 は Annict が把握していて予定が無い。
  expect(result.locals).toEqual(['局2', '局3']);
  expect(withLocals(data, [national], [{ ...day, failed: true }])[0].locals).toBeUndefined();
});

test('詳細の一覧には、同時に流す地方局と、同じ日の別の時刻の局を足す', () => {
  const station = (id: number, ch_id: number | null) => ({ id, ch_id, area: `a${id}`, name: `局${id}`, affiliation: 'TBS' });
  const data = { stations: [station(1, 6), station(2, null), station(3, null), station(4, null), station(5, null)] } as unknown as Master;
  const national = { pid: 1, tid: 7, ch_id: 6, start: 0, relay: 'TBS' } as unknown as Program;
  const slot = (id: number, tid: number, start: number, flag = 0) => ({ pid: `e${id}`, tid, station: id, start, flag }) as never;
  const day = { known: [], covered: [3, 4, 5], programs: [slot(3, 7, 3600000), slot(4, 7, 7200000, 8), slot(5, 9, 0)] };
  expect(regionals(data, [national], day, 7)).toEqual([{ start: 0, name: '局2' }, { start: 3600000, name: '局3' }]);
  expect(regionals(data, [national], { ...day, failed: true }, 7)).toEqual([]);
});
