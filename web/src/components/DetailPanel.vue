<script setup lang="ts">
import { computed, nextTick, useTemplateRef, watch } from 'vue';
import { useRouter } from 'vue-router';
import { close, selection } from '../composables/panel';
import { useBodyClass } from '../composables/page';
import { useTitleData } from '../composables/title';
import { dateTime, delay, noteParts, range } from '../lib/layout';
import DelayTag from './DelayTag.vue';
import RichText from './RichText.vue';
import TitleDetails from './TitleDetails.vue';

const router = useRouter();
const panel = useTemplateRef('panel');
const s = selection;
const { data, failed } = useTitleData(() => s.value?.tid);
useBodyClass(() => (s.value ? 'panel-open' : ''));
watch(s, () => nextTick(() => panel.value && (panel.value.scrollTop = 0)));

const time = computed(() => (s.value?.start ? range(s.value.start, s.value.end!) : s.value?.time));
// 同じ回を放送するほかの局。早い順。
const others = computed(() => {
  const value = s.value;
  if (!value?.count || !data.value) return [];
  return data.value.programs
    .filter((p) => p.count === value.count && !((p.flag ?? 0) & 8) && !(Date.parse(p.start) === value.start && data.value!.names.get(p.ch_id) === value.channel))
    .sort((a, b) => Date.parse(a.start) - Date.parse(b.start));
});
const note = computed(() => {
  const value = s.value!;
  const estimate = value.relayed ? [{ text: `${value.relayed}の番組からの推定です。実際の放送は局の番組表で確認してください。` }]
    : value.epg ? [{ text: '放送波の番組表から取り込んだ予定です。' }]
    : value.annict ? [{ text: 'Annict に登録されている放送予定です。' }] : [];
  return [...estimate, ...noteParts(value.note)];
});
const badges = computed(() => ([[2, '新番組'], [4, '最終回'], [8, '再放送'], [1, '注目']] as const)
  .filter(([bit]) => s.value!.flag & bit).map(([, name]) => name));

function openPage(event: MouseEvent) {
  event.preventDefault();
  const tid = s.value!.tid;
  close();
  router.push(`/titles/${tid}`);
}
</script>

<template>
  <aside v-if="s" ref="panel" class="panel" aria-label="番組の詳細" tabindex="-1">
    <div class="panel-head">
      <h2>{{ s.title }}</h2>
      <button type="button" aria-label="詳細を閉じる" @click="close">×</button>
    </div>
    <p class="badges"><span v-for="name in badges" :key="name">{{ name }}</span></p>
    <p v-if="delay(s.offset)" class="panel-delay">{{ delay(s.offset) }}</p>
    <p class="panel-when">{{ time }}</p>
    <p>{{ s.channel }}</p>
    <p>{{ s.sub }}</p>
    <p v-if="note.length" class="panel-note" :class="{ important: s.note.startsWith('!') }"><RichText :parts="note" /></p>
    <details v-if="others.length" open>
      <summary>第{{ s.count }}回のほかの局 ({{ others.length }})</summary>
      <ul class="notices">
        <li v-for="p in others" :key="`${p.pid}`">
          {{ dateTime(Date.parse(p.start)) }} {{ data!.names.get(p.ch_id) }} <DelayTag :offset="p.offset" />
        </li>
      </ul>
    </details>
    <p><a :href="`/titles/${s.tid}`" @click="openPage">作品ページを開く</a></p>
    <div aria-live="polite">
      <TitleDetails v-if="data" v-bind="data" in-panel :station="s.channel" />
      <p v-else class="note">{{ failed ? '詳しい情報を取得できませんでした。' : '読み込み中…' }}</p>
    </div>
  </aside>
</template>
