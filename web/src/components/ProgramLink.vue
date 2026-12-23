<script setup lang="ts">
import { open } from '../composables/panel';
import { selectionOf } from '../lib/present';
import type { ChannelInfo, Program } from '../lib/types';

// 押すと右側に詳細を出すリンク。
const props = defineProps<{ program: Program; channel?: ChannelInfo }>();
const show = (event: MouseEvent) => open(event, selectionOf(props.program, props.channel));
</script>

<template>
  <a :href="`/titles/${program.tid}`" @click="show"><slot /></a>
</template>
