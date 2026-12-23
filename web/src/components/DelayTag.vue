<script setup lang="ts">
import { delay } from '../lib/layout';

// 繰り下げ・繰り上げは、矢印の印とずれた時間を出す。
defineProps<{ offset?: number }>();
</script>

<template>
  <span v-if="delay(offset)" class="delay" :class="{ early: offset! < 0 }">{{ offset! > 0 ? '▼' : '▲' }}{{ delay(offset) }}</span>
</template>
