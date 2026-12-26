<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, useTemplateRef, watch } from 'vue';
import { channelNames, entries } from '../composables/group';
import { now } from '../composables/page';
import { addDays, dayOf, label, place, startOf, weekday } from '../lib/layout';
import { programKey } from '../lib/present';
import { href, stationKey, type State } from '../lib/schedule';
import type { ChannelInfo, Master, Program } from '../lib/types';
import GuideCell from './GuideCell.vue';
import NavLink from './NavLink.vue';

// 時刻を縦軸にした表。列は放送局 (番組表) か日 (時間軸)。
const props = defineProps<{ programs: Program[]; channels: Map<number | string, ChannelInfo>; master: Master; state: State }>();
const guide = useTemplateRef('guide');
const line = useTemplateRef('line');

const byDay = computed(() => props.state.view === 'hours');
const from = computed(() => startOf(props.state.date));

const days = computed(() => Array.from({ length: 7 }, (_, i) => {
  const date = addDays(props.state.date, i);
  const grouped = entries(props.programs.filter((p) => dayOf(p.start) === date));
  const others = new Map(grouped.map((g) => [programKey(g.program), g]));
  const items = place(grouped.map((g) => g.program), startOf(date)).map((item) => ({ ...item, group: others.get(programKey(item.program))! }));
  return { date, items, width: Math.max(1, ...items.map((item) => item.lanes)) };
}));

const columns = computed(() => {
  const { area } = props.state;
  const stations = area && !props.master.categories.some((c) => c.id === area) ? props.master.stations.filter((s) => s.area === area) : null;
  const list: ChannelInfo[] = stations
    ? stations.map((s) => ({ id: stationKey(s), name: s.name, number: s.number, logo: s.logo }))
    : props.master.channels;
  const grouped = new Map<number | string, Program[]>();
  for (const p of props.programs) {
    if (!grouped.has(p.ch_id)) grouped.set(p.ch_id, []);
    grouped.get(p.ch_id)!.push(p);
  }
  return list.filter((c) => grouped.has(c.id)).map((c) => ({ ...c, items: place(grouped.get(c.id)!, from.value) }));
});

const scale = () => guide.value!.querySelector<HTMLElement>('.hours .body')!.offsetHeight / 1440;

/** 現在時刻の線を引く。表示中の期間に今が含まれなければ null。 */
function drawNow(): number | null {
  if (!guide.value || !line.value) return null;
  let minutes = (Date.now() - from.value) / 60000;
  // 日ごとの列が並ぶ表示では、期間内ならその日の時刻の位置に引く。
  line.value.hidden = minutes < 0 || minutes >= (byDay.value ? 7 : 1) * 1440;
  minutes %= 1440;
  line.value.style.top = `${guide.value.querySelector<HTMLElement>('.head')!.offsetHeight + minutes * scale()}px`;
  // 横にスクロールしても切れないように、表の全幅に引く。
  line.value.style.width = `${guide.value.querySelector<HTMLElement>('.hours')!.offsetWidth + [...guide.value.querySelectorAll<HTMLElement>(':scope > .column')].reduce((sum, c) => sum + c.offsetWidth, 0)}px`;
  return line.value.hidden ? null : minutes;
}

// keep があれば同じ時刻の位置を保ち、無ければ現在時刻の少し前へ送る。
function settle(keep: number | null) {
  const minutes = drawNow();
  const at = keep ?? (minutes === null ? null : minutes - 30);
  if (at !== null && guide.value) guide.value.scrollTop = Math.max(0, at * scale());
}

// 同じ表示のまま中身が変わるときは、書き換える前の位置を覚えておく。
watch(() => props.programs, async () => {
  const element = guide.value;
  const keep = element ? element.scrollTop / scale() : null;
  const left = element?.scrollLeft ?? 0;
  await nextTick();
  settle(keep);
  if (guide.value) guide.value.scrollLeft = left;
}, { flush: 'pre' });
watch(now, drawNow, { flush: 'post' });
// まとめ表示の切り替えなどで列の幅が変わる。
watch([days, columns], drawNow, { flush: 'post' });
// 幅が変わったら線を引き直す。
const redraw = () => { drawNow(); };
onMounted(() => {
  settle(null);
  addEventListener('resize', redraw);
});
onUnmounted(() => removeEventListener('resize', redraw));
</script>

<template>
  <p v-if="!byDay && !columns.length" class="empty">この期間の放送予定は登録されていません。</p>
  <div v-else ref="guide" class="guide regza" :class="{ dayguide: byDay }" tabindex="0" role="region"
    :aria-label="byDay ? '時間軸の週間番組表' : '番組表'">
    <div class="hours">
      <div class="head" />
      <div class="body">
        <span v-for="i in 24" :key="i" :class="`h${(i + 4) % 24}`" :style="{ '--s': (i - 1) * 60 }">{{ i + 4 }}</span>
      </div>
    </div>
    <template v-if="byDay">
      <section v-for="day in days" :key="day.date" class="column" :style="{ '--w': day.width }">
        <h2 class="head" :class="[`wday${weekday(day.date)}`, { today: day.date === dayOf(now) }]">
          <NavLink :to="href({ ...state, view: 'grid', date: day.date })">{{ label(day.date) }}</NavLink>
        </h2>
        <div class="body">
          <GuideCell v-for="item in day.items" :key="programKey(item.program)" :item="item" :channel="channels.get(item.program.ch_id)" show-channel
            :more="item.group.others.length" :names="channelNames(item.group, channels)" />
        </div>
      </section>
    </template>
    <template v-else>
      <section v-for="column in columns" :key="column.id" class="column">
        <h2 class="head">
          <img v-if="column.logo" :src="column.logo" alt="" width="45" height="27" decoding="async">
          <span>
            <em v-if="column.number">{{ column.number }}</em>
            <RouterLink v-if="typeof column.id === 'number'" :to="`/channels/${column.id}/${state.date}`">{{ column.name }}</RouterLink>
            <template v-else>{{ column.name }}</template>
          </span>
        </h2>
        <div class="body">
          <GuideCell v-for="item in column.items" :key="programKey(item.program)" :item="item" :channel="column" />
        </div>
      </section>
    </template>
    <div ref="line" class="now" />
  </div>
</template>
