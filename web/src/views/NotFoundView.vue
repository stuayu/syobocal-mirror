<script setup lang="ts">
import PageLayout from '../components/PageLayout.vue';
import { useTitle } from '../composables/page';

useTitle(() => '見つかりません');
</script>

<template>
  <PageLayout>
    <h1>ページが見つかりません</h1>
    <p><RouterLink to="/">今日の放送表へ</RouterLink></p>
  </PageLayout>
</template>
