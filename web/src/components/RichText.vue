<script setup lang="ts">
import { linkLabel, type Part } from '../lib/layout';

// 文章とリンクを並べる。HTML は組み立てず、テキストとして出す。
defineProps<{ parts: Part[] }>();
</script>

<template>
  <template v-for="(part, i) in parts" :key="i">
    <a v-if="part.url" :href="part.url" target="_blank" rel="noopener noreferrer" :title="part.url">{{ linkLabel(part) }}</a>
    <template v-else>{{ part.text }}</template>
  </template>
</template>
