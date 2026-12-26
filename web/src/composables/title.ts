import { shallowRef, watch } from 'vue';
import { cached, channelList, revision } from '../lib/api';
import { readable } from '../lib/present';
import type { ApiProgram, TitleDetail } from '../lib/types';

export interface TitleData {
  title: TitleDetail;
  programs: ApiProgram[];
  names: Map<number, string>;
}

/** 作品の詳細と放送予定をまとめて読む。 */
export function useTitleData(tid: () => number | undefined) {
  const data = shallowRef<TitleData | null>(null);
  const failed = shallowRef(false);
  let turn = 0;
  watch([tid, revision], async ([id]) => {
    const current = ++turn;
    failed.value = false;
    if (data.value?.title.tid !== id) data.value = null;
    if (!id) return;
    try {
      const [title, schedule, list] = await Promise.all([
        cached<TitleDetail>(`/api/v1/titles/${id}.json`),
        cached<{ programs: ApiProgram[] }>(`/api/v1/titles/${id}/programs.json`),
        channelList(),
      ]);
      if (current === turn) data.value = { title, programs: schedule.programs.map(readable), names: new Map(list.channels.map((c) => [c.ch_id, c.name])) };
    } catch {
      if (current === turn) failed.value = true;
    }
  }, { immediate: true });
  return { data, failed };
}
