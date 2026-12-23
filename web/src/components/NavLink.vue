<script setup lang="ts">
// 「今の表示」は呼び出し側が決める (RouterLink の自動判定は使わない)。
defineProps<{ to: string; current?: boolean }>();
</script>

<template>
  <RouterLink v-slot="{ href, navigate }" :to="to" custom>
    <a :href="href" :aria-current="current ? 'page' : undefined" @click="navigate"><slot /></a>
  </RouterLink>
</template>
