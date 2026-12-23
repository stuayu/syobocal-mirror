<script setup lang="ts">
import { computed } from 'vue';
import { LOCALE } from '../lib/layout';

const props = defineProps<{ updated?: string | null }>();
const text = computed(() =>
  props.updated ? new Date(props.updated).toLocaleString(LOCALE, { timeZone: 'Asia/Tokyo', dateStyle: 'short', timeStyle: 'short' }) : '');
</script>

<template>
  <footer>
    <a href="https://cal.syoboi.jp/" rel="noopener noreferrer">しょぼいカレンダー</a> の非公式ミラー<span v-if="text"> · 更新 {{ text }}</span>
  </footer>
</template>
