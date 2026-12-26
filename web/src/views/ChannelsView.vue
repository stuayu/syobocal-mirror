<script setup lang="ts">
import { computed, inject, ref, shallowRef, watch } from 'vue';
import PageLayout from '../components/PageLayout.vue';
import ProgramLink from '../components/ProgramLink.vue';
import { now, useTitle } from '../composables/page';
import { channelList, day, master as loadMaster, revision, slots } from '../lib/api';
import { addDays, clock, dayOf } from '../lib/layout';
import FlagTags from '../components/FlagTags.vue';
import { titleOf, two } from '../lib/present';
import { isGround, relayed, stationKey } from '../lib/schedule';
import type { ChannelInfo, ChannelList, Master, Program } from '../lib/types';

useTitle(() => '放送局');
const today = computed(() => dayOf(now.value));
const data = shallowRef<{ master: Master; list: ChannelList } | null>(null);
const programs = shallowRef<Program[]>([]);
const extra = shallowRef<Program[]>([]);
const failed = shallowRef(false);
const chosen = ref<string | undefined>(inject<string | undefined>('defaultArea'));

// 本家の分類。放送波から補った局は含めない。
const groups = computed(() => {
  if (!data.value) return [];
  const { groups, channels } = data.value.list;
  const own = channels.filter((c) => c.source === 'syobocal');
  const known = new Set(groups.map((g) => g.ch_gid));
  return [...groups, { ch_gid: -1, name: 'その他' }].map((g) => ({
    id: `g${g.ch_gid}`,
    name: g.name,
    channels: own.filter((c) => (g.ch_gid < 0 ? !known.has(c.ch_gid!) : c.ch_gid === g.ch_gid))
      .sort((a, b) => (a.number ?? 100000) - (b.number ?? 100000) || a.ch_id - b.ch_id),
  })).filter((g) => g.channels.length);
});
const areas = computed(() => data.value?.master.areas.map(([id, name]) => ({ id, name })) ?? []);
const current = computed(() =>
  [...areas.value, ...groups.value].find((t) => t.id === chosen.value)?.id ?? areas.value[0]?.id ?? groups.value[0]?.id);

watch([revision, today], async () => {
  try {
    const [master, list, before, after] = await Promise.all([loadMaster(), channelList(), day(addDays(today.value, -1)), day(today.value)]);
    data.value = { master, list };
    programs.value = [...before, ...after];
    failed.value = false;
  } catch {
    failed.value = true;
  }
}, { immediate: true });

// 本家に局の無い地方局の予定は、地域を選んだときに足す。
watch([current, data, programs], async ([area]) => {
  extra.value = [];
  const master = data.value?.master;
  if (!master || !isGround(master, area) || !areas.value.some((a) => a.id === area)) return;
  const annict = await Promise.all([slots(area, addDays(today.value, -1)), slots(area, today.value)]);
  if (current.value === area) extra.value = relayed(master, area, programs.value, annict);
});

const group = computed(() => groups.value.find((g) => g.id === current.value));
const rows = computed<ChannelInfo[]>(() => {
  const master = data.value?.master;
  if (!master) return [];
  if (group.value) {
    const logos = new Map(master.channels.map((c) => [c.id, c.logo]));
    return group.value.channels.map((c) => ({ id: c.ch_id, name: c.name, number: c.number, logo: logos.get(c.ch_id) ?? null }));
  }
  return master.stations.filter((s) => s.area === current.value)
    .map((s) => ({ id: stationKey(s), name: s.name, number: s.number, logo: s.logo }));
});

/** 局ごとの、放送中と次の番組。 */
const onAir = computed(() => {
  const map = new Map<number | string, Program[]>();
  for (const p of [...programs.value, ...extra.value].sort((a, b) => a.start - b.start)) {
    if (p.end <= now.value) continue;
    const list = map.get(p.ch_id) ?? [];
    if (list.length < 2) map.set(p.ch_id, [...list, p]);
  }
  return map;
});
function cells(id: number | string): (Program | undefined)[] {
  const [first, second] = onAir.value.get(id) ?? [];
  return first && first.start > now.value ? [undefined, first] : [first, second];
}
const time = (ms: number) => {
  const { hour, minute } = clock(ms, dayOf(ms));
  return `${two(hour)}:${two(minute)}`;
};
</script>

<template>
  <PageLayout>
    <h1>放送局</h1>
    <p v-if="failed" class="empty">データを取得できませんでした。</p>
    <template v-else-if="data">
      <nav class="chips" aria-label="地域">
        <button v-for="t in areas" :key="t.id" type="button" :aria-pressed="current === t.id" @click="chosen = t.id">{{ t.name }}</button>
      </nav>
      <details v-if="groups.length" class="classes" :open="!areas.length">
        <summary>本家の分類<span v-if="group">: {{ group.name }}</span></summary>
        <nav class="chips" aria-label="本家の分類">
          <button v-for="t in groups" :key="t.id" type="button" :aria-pressed="current === t.id" @click="chosen = t.id">{{ t.name }}</button>
        </nav>
      </details>
      <p v-if="!rows.length" class="empty">まだ同期されていません。</p>
      <table v-else class="stations">
        <thead><tr><th>局</th><th>放送中</th><th>次の番組</th></tr></thead>
        <tbody>
          <tr v-for="c in rows" :key="c.id">
            <th scope="row">
              <em>{{ c.number }}</em>
              <img v-if="c.logo" :src="c.logo" alt="" width="30" height="18" loading="lazy">
              <RouterLink v-if="typeof c.id === 'number'" :to="`/channels/${c.id}/${today}`">{{ c.name }}</RouterLink>
              <span v-else>{{ c.name }}</span>
            </th>
            <td v-for="(p, i) in cells(c.id)" :key="i">
              <ProgramLink v-if="p" :program="p" :channel="c">
                <time>{{ time(p.start) }}</time> {{ titleOf(p) }}<small v-if="p.count"> #{{ p.count }}</small><FlagTags :flag="p.flag" :comment="p.comment" /><small v-if="p.subtitle"> {{ p.subtitle }}</small><small v-if="p.annict"> Annict</small><small v-else-if="p.relayed"> 系列</small>
              </ProgramLink>
            </td>
          </tr>
        </tbody>
      </table>
    </template>
  </PageLayout>
</template>
