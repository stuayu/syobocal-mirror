<script setup lang="ts">
import { computed } from 'vue';
import { useRoute } from 'vue-router';
import PageLayout from '../components/PageLayout.vue';
import TitleDetails from '../components/TitleDetails.vue';
import { useTitle } from '../composables/page';
import { useTitleData } from '../composables/title';

const route = useRoute();
const { data, failed } = useTitleData(() => Number(route.params.tid) || undefined);
const name = computed(() => data.value?.title.title);
useTitle(() => name.value);
</script>

<template>
  <PageLayout>
    <div v-if="data" class="title-page">
      <h1>{{ data.title.title }}</h1>
      <TitleDetails v-bind="data" />
    </div>
    <p v-else-if="failed" class="empty">作品を取得できませんでした。</p>
    <p v-else class="empty">読み込み中…</p>
  </PageLayout>
</template>
