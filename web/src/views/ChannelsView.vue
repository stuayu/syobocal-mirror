<script setup lang="ts">
import { computed, shallowRef, watch } from 'vue';
import PageLayout from '../components/PageLayout.vue';
import { useTitle } from '../composables/page';
import { channelList, master as loadMaster, revision } from '../lib/api';
import { dayOf } from '../lib/layout';
import type { ChannelList, Master } from '../lib/types';

useTitle(() => '放送局');
const today = dayOf(Date.now());
const data = shallowRef<{ master: Master; list: ChannelList } | null>(null);
const failed = shallowRef(false);
watch(revision, async () => {
  try {
    const [master, list] = await Promise.all([loadMaster(), channelList()]);
    data.value = { master, list };
  } catch {
    failed.value = true;
  }
}, { immediate: true });

const areas = computed(() => data.value?.master.areas.map(([id, name]) => ({
  id, name, stations: data.value!.master.stations.filter((s) => s.area === id),
})) ?? []);

// 本家の分類。放送波から補った局は含めない。
const groups = computed(() => {
  if (!data.value) return [];
  const { groups, channels } = data.value.list;
  const own = channels.filter((c) => c.source === 'syobocal');
  const known = new Set(groups.map((g) => g.ch_gid));
  const list = [...groups, { ch_gid: -1, name: 'その他' }].map((g) => ({
    ...g,
    channels: own.filter((c) => (g.ch_gid < 0 ? !known.has(c.ch_gid!) : c.ch_gid === g.ch_gid))
      .sort((a, b) => (a.number ?? 100000) - (b.number ?? 100000) || a.ch_id - b.ch_id),
  }));
  return list.filter((g) => g.channels.length);
});
</script>

<template>
  <PageLayout>
    <h1>放送局</h1>
    <p v-if="failed" class="empty">データを取得できませんでした。</p>
    <template v-else-if="data">
      <section v-for="area in areas" :key="area.id">
        <h2><RouterLink :to="`/schedule/${today}/areas/${area.id}`">{{ area.name }}</RouterLink></h2>
        <ul class="grid">
          <li v-for="s in area.stations" :key="s.id">
            <div v-if="!s.ch_id">
              <img v-if="s.logo" :src="s.logo" alt="" width="45" height="27" loading="lazy">
              <span><em v-if="s.number">{{ s.number }}</em> {{ s.name }}<small>予定の登録なし</small></span>
            </div>
            <RouterLink v-else :to="`/channels/${s.ch_id}/${today}`">
              <img v-if="s.logo" :src="s.logo" alt="" width="45" height="27" loading="lazy">
              <span><em v-if="s.number">{{ s.number }}</em> {{ s.name }}</span>
            </RouterLink>
          </li>
        </ul>
      </section>
      <h2 v-if="areas.length">しょぼいカレンダーの分類</h2>
      <details v-for="g in groups" :key="g.ch_gid" :open="!areas.length">
        <summary>{{ g.name }}</summary>
        <ul class="grid">
          <li v-for="c in g.channels" :key="c.ch_id"><RouterLink :to="`/channels/${c.ch_id}/${today}`">{{ c.name }}</RouterLink></li>
        </ul>
      </details>
      <p v-if="!groups.length" class="empty">まだ同期されていません。</p>
    </template>
  </PageLayout>
</template>
