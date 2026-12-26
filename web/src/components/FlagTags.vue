<script setup lang="ts">
import { computed } from 'vue';

// 本家の印 (注・新・終・再)。「!」で始まるコメントの放送には ！ も出す。
const props = defineProps<{ flag?: number | null; comment?: string | null }>();
const tags = computed(() => ([[2, '新', '新番組'], [4, '終', '最終回'], [8, '再', '再放送'], [1, '注', '注目']] as const)
  .filter(([bit]) => (props.flag ?? 0) & bit));
</script>

<template><abbr v-if="comment?.startsWith('!')" class="flag flag4" title="重要なコメントあり">！</abbr><abbr v-for="[bit, mark, name] in tags" :key="bit" :class="['flag', `flag${bit}`]" :title="name">{{ mark }}</abbr></template>
