<script setup lang="ts">
import { computed, shallowRef, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import PageLayout from '../components/PageLayout.vue';
import ProgramList from '../components/ProgramList.vue';
import { useTitle } from '../composables/page';
import { cached, channelList, revision } from '../lib/api';
import { addDays, label } from '../lib/layout';
import { readable } from '../lib/present';
import type { ApiProgram, ChannelInfo, ChannelList, Program } from '../lib/types';

const route = useRoute();
const router = useRouter();
const id = computed(() => Number(route.params.id));
const date = computed(() => String(route.params.date));

const data = shallowRef<{ channel: ChannelList['channels'][number]; programs: Program[]; date: string } | null>(null);
const failed = shallowRef(false);
let turn = 0;
watch([id, date, revision], async () => {
  const current = ++turn;
  failed.value = false;
  try {
    const [list, day] = await Promise.all([
      channelList(), cached<{ programs: ApiProgram[] }>(`/api/v1/channels/${id.value}/days/${date.value}.json`),
    ]);
    const channel = list.channels.find((c) => c.ch_id === id.value);
    if (current !== turn) return;
    if (!channel) throw new Error('unknown channel');
    data.value = { channel, date: date.value, programs: day.programs.map((p) => ({ ...readable(p), start: Date.parse(p.start), end: Date.parse(p.end) })) };
  } catch {
    if (current === turn) failed.value = true;
  }
}, { immediate: true });

useTitle(() => (data.value ? `${data.value.channel.name} ${label(date.value)}` : undefined));
const channels = computed(() => new Map<number | string, ChannelInfo>(data.value
  ? [[id.value, { id: id.value, name: data.value.channel.name, number: data.value.channel.number, logo: null }]] : []));
const web = computed(() => /^https?:\/\//i.test(data.value?.channel.url ?? ''));
const day = (step: number) => `/channels/${id.value}/${addDays(date.value, step)}`;
function jump(event: Event) {
  const value = (event.target as HTMLInputElement).value;
  if (value) router.push(`/channels/${id.value}/${value}`);
}
</script>

<template>
  <PageLayout>
    <p v-if="failed" class="empty">放送局の予定を取得できませんでした。</p>
    <template v-else-if="data">
      <h1>{{ data.channel.name }}</h1>
      <h2><time :datetime="date">{{ label(date) }}</time></h2>
      <p>
        <a v-if="web" :href="data.channel.url" rel="nofollow noopener noreferrer">{{ data.channel.url }}</a>
        <template v-else>{{ data.channel.url }}</template>
      </p>
      <nav class="days dates" aria-label="日付の移動">
        <RouterLink :to="day(-1)" rel="prev">← 前日</RouterLink>
        <label><input type="date" :aria-label="label(date)" :value="date" @change="jump"></label>
        <RouterLink :to="day(1)" rel="next">翌日 →</RouterLink>
      </nav>
      <p v-if="!data.programs.length" class="empty">この日の放送予定は登録されていません。</p>
      <ProgramList v-else :programs="data.programs" :channels="channels" :date="data.date" hide-channel />
    </template>
  </PageLayout>
</template>
