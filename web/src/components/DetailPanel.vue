<script setup lang="ts">
import { computed, nextTick, useTemplateRef, watch } from 'vue';
import { useRouter } from 'vue-router';
import { close, selection } from '../composables/panel';
import { useBodyClass } from '../composables/page';
import { useTitleData } from '../composables/title';
import { delay, noteParts, range } from '../lib/layout';
import RichText from './RichText.vue';
import TitleDetails from './TitleDetails.vue';

const router = useRouter();
const panel = useTemplateRef('panel');
const s = selection;
const { data, failed } = useTitleData(() => s.value?.tid);
useBodyClass(() => (s.value ? 'panel-open' : ''));
watch(s, () => nextTick(() => panel.value && (panel.value.scrollTop = 0)));

const time = computed(() => {
  const value = s.value;
  if (!value?.start) return value?.time;
  const delayed = delay(value.offset);
  return `${range(value.start, value.end!)}${delayed ? ` (${delayed})` : ''}`;
});
const note = computed(() => {
  const value = s.value!;
  const estimate = value.relayed ? [{ text: `${value.relayed}の番組からの推定です。実際の放送は局の番組表で確認してください。` }]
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
    <p class="panel-when">{{ time }}</p>
    <p>{{ s.channel }}</p>
    <p>{{ s.sub }}</p>
    <p class="note"><span><RichText :parts="note" /></span></p>
    <p><a :href="`/titles/${s.tid}`" @click="openPage">作品ページを開く</a></p>
    <div aria-live="polite">
      <TitleDetails v-if="data" v-bind="data" in-panel />
      <p v-else class="note">{{ failed ? '詳しい情報を取得できませんでした。' : '読み込み中…' }}</p>
    </div>
  </aside>
</template>
