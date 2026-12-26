import { expect, test } from 'vitest';
import { relayed } from '../src/lib/schedule';
import type { Master, Program } from '../src/lib/types';

test('番組表の予定がある放送は、系列の推定で重ねない', () => {
  const data = { stations: [{ id: 1, area: 'akita', affiliation: 'TBS', ch_id: null }] } as unknown as Master;
  const national = { pid: 1, tid: 7, ch_id: 6, start: 0, end: 1, relay: 'TBS' } as unknown as Program;
  const slot = { pid: 'e1', tid: 7, station: 1, start: 0, end: 1, epg: true };
  const list = relayed(data, 'akita', [national], [{ known: [], covered: [], programs: [slot] as never }]);
  expect(list.map((p) => p.pid)).toEqual(['e1']);
});
