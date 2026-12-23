<script setup lang="ts">
import { computed } from 'vue';
import type { Line } from '../lib/layout';
import RichText from './RichText.vue';

const props = defineProps<{ lines: Line[] }>();
// 「:項目:内容」が続くところは 2 列の表にまとめる。
const blocks = computed(() => {
  const list: { pairs?: Line[]; line?: Line }[] = [];
  for (const line of props.lines) {
    if (line.key === undefined) list.push({ line });
    else if (list.at(-1)?.pairs) list.at(-1)!.pairs!.push(line);
    else list.push({ pairs: [line] });
  }
  return list;
});
</script>

<template>
  <template v-for="(block, i) in blocks" :key="i">
    <dl v-if="block.pairs">
      <template v-for="(pair, j) in block.pairs" :key="j">
        <dt>{{ pair.key }}</dt>
        <dd><RichText :parts="pair.value!" /></dd>
      </template>
    </dl>
    <h4 v-else-if="block.line!.heading !== undefined">{{ block.line!.heading }}</h4>
    <p v-else><RichText :parts="block.line!.text!" /></p>
  </template>
</template>
