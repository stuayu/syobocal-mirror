<script setup lang="ts">
import { computed, shallowRef, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import NavLink from '../components/NavLink.vue';
import PageLayout from '../components/PageLayout.vue';
import { useTitle } from '../composables/page';
import { cached, revision } from '../lib/api';

interface Result {
  titles: { tid: number; title: string; first_year: number | null; first_month: number | null }[];
  more: boolean;
}

const route = useRoute();
const router = useRouter();
const SEASONS = ['冬', '春', '夏', '秋'];
const thisYear = new Date().getFullYear();
const years = Array.from({ length: 10 }, (_, i) => thisYear - i);

const text = computed(() => String(route.query.q ?? '').trim().slice(0, 100));
const year = computed(() => Number(route.params.year) || 0);
const season = computed(() => Number(route.params.season) || 0);
const page = computed(() => Math.min(Math.max(Number(route.query.page) || 1, 1), 1000));
const heading = computed(() => (year.value ? `${year.value}年${SEASONS[season.value - 1]}の作品` : '作品'));
useTitle(() => '作品');

const result = shallowRef<Result | null>(null);
const failed = shallowRef(false);
const input = shallowRef('');
let turn = 0;
watch([text, year, season, page, revision], async () => {
  const current = ++turn;
  input.value = text.value;
  const query = new URLSearchParams();
  if (text.value) query.set('q', text.value);
  if (year.value) {
    query.set('year', String(year.value));
    query.set('season', String(season.value));
  }
  if (page.value > 1) query.set('page', String(page.value));
  try {
    const data = await cached<Result>(`/ui/titles.json${query.size ? `?${query}` : ''}`);
    if (current === turn) {
      result.value = data;
      failed.value = false;
    }
  } catch {
    if (current === turn) failed.value = true;
  }
}, { immediate: true });

const search = () => router.push({ path: '/titles', query: input.value ? { q: input.value } : {} });
const pageLink = (to: number) => router.resolve({ path: route.path, query: { q: text.value || undefined, page: to > 1 ? String(to) : undefined } }).fullPath;
</script>

<template>
  <PageLayout>
    <h1>{{ heading }}</h1>
    <form role="search" action="/titles" @submit.prevent="search">
      <label for="q">タイトル・よみで検索</label>
      <div class="row">
        <input id="q" v-model="input" name="q" type="search" maxlength="100">
        <button type="submit">検索</button>
      </div>
    </form>
    <details>
      <summary>放送時期で絞り込む</summary>
      <nav v-for="y in years" :key="y" class="chips" :aria-label="`${y}年`">
        <span>{{ y }}</span>
        <NavLink v-for="(name, i) in SEASONS" :key="name" :to="`/titles/season/${y}/${i + 1}`" :current="year === y && season === i + 1">{{ name }}</NavLink>
      </nav>
    </details>
    <p v-if="failed" class="empty">データを取得できませんでした。</p>
    <p v-else-if="result && !result.titles.length" class="empty">該当する作品はありません。</p>
    <ul v-else-if="result" class="titles">
      <li v-for="t in result.titles" :key="t.tid">
        <RouterLink :to="`/titles/${t.tid}`">{{ t.title }}</RouterLink>
        <span v-if="t.first_year" class="note">{{ t.first_year }}年{{ t.first_month }}月</span>
      </li>
    </ul>
    <nav class="days" aria-label="ページ">
      <RouterLink v-if="page > 1" :to="pageLink(page - 1)" rel="prev">← 前へ</RouterLink>
      <RouterLink v-if="result?.more" :to="pageLink(page + 1)" rel="next">次へ →</RouterLink>
    </nav>
  </PageLayout>
</template>
