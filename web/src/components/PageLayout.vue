<script setup lang="ts">
import { onMounted, shallowRef } from 'vue';
import { useRoute } from 'vue-router';
import { cached } from '../lib/api';
import NavLink from './NavLink.vue';
import SiteFooter from './SiteFooter.vue';

const route = useRoute();
const LINKS = [['/', '放送表'], ['/titles', '作品'], ['/channels', '放送局'], ['/about', 'このサイト']];
const current = (to: string) => to !== '/' && (route.path === to || route.path.startsWith(`${to}/`));

// 放送表以外のページの枠。
const updated = shallowRef<string | null>(null);
onMounted(() => cached<{ updated_at: string | null }>('/api/v1/meta.json').then((m) => (updated.value = m.updated_at)).catch(() => {}));
</script>

<template>
  <header class="site">
    <NavLink to="/" class="brand">番組暦</NavLink>
    <nav aria-label="メイン">
      <NavLink v-for="[to, name] in LINKS" :key="to" :to="to" :current="current(to)">{{ name }}</NavLink>
    </nav>
  </header>
  <main id="main"><slot /></main>
  <SiteFooter :updated="updated" />
</template>
