<script setup lang="ts">
import { computed, inject } from 'vue';
import { useRouter } from 'vue-router';
import { grouping } from '../composables/group';
import { href, VIEWS, type State } from '../lib/schedule';
import type { Master } from '../lib/types';
import NavLink from './NavLink.vue';

const props = defineProps<{ master: Master; state: State }>();
const router = useRouter();
const defaultArea = inject<string | undefined>('defaultArea');

const ground = computed(() => props.master.areas.filter(([id]) => id !== 'bs' && id !== 'cs'));
const onGround = computed(() => ground.value.some(([id]) => id === props.state.area));
const home = computed(() => [props.state.area, defaultArea, 'kanto'].find((want) => ground.value.some(([id]) => id === want)) ?? ground.value[0]?.[0]);
const satellites = computed(() => props.master.areas.filter(([id]) => id === 'bs' || id === 'cs'));
const scope = (area?: string) => href({ ...props.state, area, group: undefined });
const go = (event: Event) => router.push((event.target as HTMLSelectElement).value);
</script>

<template>
  <nav class="chips" aria-label="放送の種類">
    <NavLink :to="scope()" :current="!state.area && !state.group">すべて</NavLink>
    <NavLink v-if="ground.length" :to="scope(home)" :current="onGround">地デジ</NavLink>
    <NavLink v-for="[id, name] in satellites" :key="id" :to="scope(id)" :current="state.area === id">{{ name }}</NavLink>
    <NavLink v-for="c in master.categories" :key="c.id" :to="scope(c.id)" :current="state.area === c.id">{{ c.name }}</NavLink>
    <select v-if="onGround" aria-label="地デジの地域" :value="scope(state.area)" @change="go">
      <option v-for="[id, name] in ground" :key="id" :value="scope(id)">{{ name }}</option>
    </select>
  </nav>
  <nav class="views" aria-label="表示の切り替え">
    <NavLink v-for="[view, name] in VIEWS" :key="view" :to="href({ ...state, view })" :current="state.view === view">{{ name }}</NavLink>
  </nav>
  <label v-if="state.view !== 'grid'" class="grouping"><input v-model="grouping" type="checkbox">同時放送をまとめる</label>
</template>
