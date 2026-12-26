import { ref, watch } from 'vue';
import { groupSimultaneous, type Grouped } from '../lib/group';
import type { ChannelInfo, Program } from '../lib/types';

const KEY = 'groupSimultaneous';
const read = () => {
  try { return localStorage.getItem(KEY) !== '0'; } catch { return true; }
};

/** 同時放送をまとめるか。端末に覚えておく。 */
export const grouping = ref(read());
watch(grouping, (on) => {
  try { localStorage.setItem(KEY, on ? '1' : '0'); } catch { /* 保存できなくても画面は切り替える */ }
});

export const entries = (programs: Program[]): Grouped[] =>
  grouping.value ? groupSimultaneous(programs) : programs.map((program) => ({ program, others: [], more: 0 }));

export const channelNames = (entry: Grouped, channels: Map<number | string, ChannelInfo>) =>
  [...[entry.program, ...entry.others].map((p) => channels.get(p.ch_id)?.name),
    ...([entry.program, ...entry.others].find((p) => p.locals)?.locals ?? [])].filter(Boolean).join('、');
