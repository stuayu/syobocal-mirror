<script setup lang="ts">
import { computed, inject, onUnmounted, shallowRef, useTemplateRef, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import GuideTable from '../components/GuideTable.vue';
import NavLink from '../components/NavLink.vue';
import ProgramList from '../components/ProgramList.vue';
import ScopeControls from '../components/ScopeControls.vue';
import SiteFooter from '../components/SiteFooter.vue';
import WeekList from '../components/WeekList.vue';
import { now, useBodyClass, useTitle } from '../composables/page';
import { day, master as loadMaster, revision, slots } from '../lib/api';
import { addDays, dayOf, label, startOf } from '../lib/layout';
import { channelFilter, channelMap, href, isGround, isWeek, relayed, span, withLocals, VIEWS, type State, type View } from '../lib/schedule';
import type { ChannelInfo, Master, Program } from '../lib/types';

const route = useRoute();
const router = useRouter();
const defaultArea = inject<string | undefined>('defaultArea');

const state = computed<State>(() => {
  const view = route.meta.view as View;
  if (route.path === '/') return { view, date: dayOf(now.value), area: defaultArea };
  const { date, area, group } = route.params as Record<string, string | undefined>;
  return { view, date: date!, area, group };
});
const key = computed(() => href(state.value));

interface Model {
  state: State;
  master: Master;
  programs: Program[];
  channels: Map<number | string, ChannelInfo>;
}
const model = shallowRef<Model | null>(null);
const failed = shallowRef(false);
const loading = shallowRef(false);
let turn = 0;

async function load() {
  const current = ++turn;
  const target = state.value;
  loading.value = true;
  try {
    const dates = span(target.view, target.date);
    const [master, ...lists] = await Promise.all([loadMaster(), ...dates.map(day)]);
    const local = isGround(master, target.area) ? await Promise.all(dates.map((date) => slots(target.area!, date))) : null;
    // 「すべて」では、同時に流す地方局を数える。
    const everywhere = !target.area && !target.group ? await Promise.all(dates.map((date) => slots('all', date))) : null;
    if (current !== turn) return;
    let programs = lists.flat();
    const extra = local ? relayed(master, target.area!, programs, local) : [];
    const filter = channelFilter(master, target);
    if (filter) programs = programs.filter((p) => filter.has(p.ch_id));
    programs = programs.concat(extra);
    if (everywhere) programs = withLocals(master, programs, everywhere);
    const from = startOf(target.date);
    if (target.view === 'grid') programs = programs.filter((p) => p.end > from && p.start < from + 86400000);
    model.value = { state: target, master, programs, channels: channelMap(master, target.area) };
    failed.value = false;
    prefetch(target);
  } catch {
    if (current === turn) failed.value = true;
  } finally {
    if (current === turn) loading.value = false;
  }
}

// 前後の期間を先に取っておく。
function prefetch(target: State) {
  const step = isWeek(target.view) ? 7 : 1;
  const idle = window.requestIdleCallback ?? ((run: () => void) => setTimeout(run, 200));
  idle(() => {
    for (const date of [addDays(target.date, step), addDays(target.date, -step)]) {
      for (const d of span(target.view, date)) day(d).catch(() => {});
    }
  });
}

watch([key, revision], load, { immediate: true });
watch(loading, (value) => document.documentElement.classList.toggle('loading', value));
const timer = setInterval(load, 300000);
onUnmounted(() => {
  clearInterval(timer);
  document.documentElement.classList.remove('loading');
});

const week = computed(() => isWeek(state.value.view));
const step = computed(() => (week.value ? 7 : 1));
const scopeName = computed(() => {
  const { area } = state.value;
  return model.value?.master.areas.find(([id]) => id === area)?.[1] ?? model.value?.master.categories.find((c) => c.id === area)?.name ?? 'すべて';
});
const viewName = computed(() => VIEWS.find(([view]) => view === state.value.view)![1]);
const heading = computed(() => (week.value ? `${label(state.value.date)}からの 1 週間` : `${label(state.value.date)}の放送`));
useTitle(() => heading.value);
useBodyClass(() => ({ week: 'fill-wide', hours: 'fill', grid: 'fill', list: '' })[state.value.view]);

const menu = useTemplateRef('menu');
const query = shallowRef('');
watch(key, () => menu.value?.hidePopover?.());
function jump(event: Event) {
  const date = (event.target as HTMLInputElement).value;
  if (date) router.push(href({ ...state.value, date }));
}
const search = () => router.push({ path: '/titles', query: query.value ? { q: query.value } : {} });
</script>

<template>
  <header class="bar">
    <NavLink to="/" class="brand">番組暦</NavLink>
    <nav class="dates" aria-label="日付の移動">
      <NavLink rel="prev" :to="href({ ...state, date: addDays(state.date, -step) })" :aria-label="week ? '前週' : '前日'">‹</NavLink>
      <input type="date" aria-label="日付" :value="state.date" @change="jump">
      <NavLink rel="next" :to="href({ ...state, date: addDays(state.date, step) })" :aria-label="week ? '翌週' : '翌日'">›</NavLink>
    </nav>
    <div class="quick">
      <ScopeControls v-if="model" :master="model.master" :state="state" />
    </div>
    <button type="button" class="current" popovertarget="menu">{{ scopeName }} · {{ viewName }}</button>
    <button type="button" class="more" popovertarget="menu" aria-label="表示と絞り込み、検索">⋯</button>
  </header>
  <div id="menu" ref="menu" popover>
    <div id="menu-controls">
      <ScopeControls v-if="model" :master="model.master" :state="state" />
    </div>
    <h2>作品を検索</h2>
    <form role="search" class="row" action="/titles" @submit.prevent="search">
      <input v-model="query" name="q" type="search" maxlength="100" aria-label="作品名・よみ">
      <button type="submit">検索</button>
    </form>
    <nav class="links" aria-label="メイン">
      <RouterLink to="/titles">作品一覧</RouterLink>
      <RouterLink to="/channels">放送局</RouterLink>
      <RouterLink to="/about">このサイト</RouterLink>
    </nav>
  </div>
  <main id="main" :class="{ wide: state.view !== 'list' }">
    <h1 class="sr">{{ heading }}</h1>
    <div id="schedule">
      <p v-if="failed" class="empty">データを取得できませんでした。通信を確認して、もう一度開いてください。</p>
      <template v-else-if="model">
        <WeekList v-if="model.state.view === 'week'" v-bind="model" />
        <p v-else-if="model.state.view === 'list' && !model.programs.length" class="empty">この期間の放送予定は登録されていません。</p>
        <ProgramList v-else-if="model.state.view === 'list'" :programs="model.programs" :channels="model.channels" :date="model.state.date" />
        <GuideTable v-else :key="model.state.view" v-bind="model" />
      </template>
    </div>
  </main>
  <SiteFooter :updated="model?.master.updated_at" />
</template>
