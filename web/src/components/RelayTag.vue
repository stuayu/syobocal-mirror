<script setup lang="ts">
import type { Program } from '../lib/types';

defineProps<{ program: Program }>();
</script>

<template>
  <span v-if="program.annict" class="relay" title="Annict の放送予定">Annict</span>
  <span v-else-if="program.relayed" class="relay" :title="`${program.relay}の番組からの推定`">系列</span>
</template>
