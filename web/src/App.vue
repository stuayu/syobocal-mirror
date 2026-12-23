<script setup lang="ts">
import { onMounted, onUnmounted, provide } from 'vue';
import { useRoute } from 'vue-router';
import { watch } from 'vue';
import DetailPanel from './components/DetailPanel.vue';
import { close, selection } from './composables/panel';
import { invalidate } from './lib/api';

const props = defineProps<{ defaultArea?: string }>();
provide('defaultArea', props.defaultArea);

const route = useRoute();
// 別の画面へ移ったら詳細は閉じる (放送表の中の切り替えでは残す)。
watch(() => route.matched[0]?.meta.view !== undefined, close);

function keydown(event: KeyboardEvent) {
  if (event.key === 'Escape' && selection.value) return close();
  const target = event.target as HTMLElement;
  if (event.metaKey || event.ctrlKey || event.altKey || target.closest('input, select, textarea, [popover]')) return;
  const rel = ({ '[': 'prev', ']': 'next', ArrowLeft: 'prev', ArrowRight: 'next' } as Record<string, string>)[event.key];
  // 表の中にいるときの矢印は、表の横スクロールに使う。
  if (!rel || (event.key.startsWith('Arrow') && target.closest('.guide, .week'))) return;
  document.querySelector<HTMLElement>(`.dates a[rel="${rel}"]`)?.click();
}

function message(event: MessageEvent) {
  if (event.data?.type === 'updated') invalidate(event.data.url);
}

onMounted(() => {
  document.addEventListener('keydown', keydown);
  // 画面・CSS/JS・ロゴ・データを端末に保存し、次からはすぐ表示する (HTTPS か localhost のみ)。
  if ('serviceWorker' in navigator) {
    navigator.serviceWorker.register('/sw.js').catch(() => {});
    navigator.serviceWorker.addEventListener('message', message);
  }
});
onUnmounted(() => document.removeEventListener('keydown', keydown));
</script>

<template>
  <a class="skip" href="#main">本文へ移動</a>
  <div class="app">
    <RouterView />
  </div>
  <DetailPanel />
</template>
