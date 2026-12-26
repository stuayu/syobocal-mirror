<script setup lang="ts">
import { computed } from 'vue';
import { channelNames, entries } from '../composables/group';
import { selection } from '../composables/panel';
import { now } from '../composables/page';
import { addDays, clock, dayOf, label, noteText, weekday } from '../lib/layout';
import { programKey, titleOf, two } from '../lib/present';
import { href, type State } from '../lib/schedule';
import type { ChannelInfo, Program } from '../lib/types';
import DelayTag from './DelayTag.vue';
import FlagTags from './FlagTags.vue';
import NavLink from './NavLink.vue';
import ProgramLink from './ProgramLink.vue';
import RelayTag from './RelayTag.vue';

const props = defineProps<{ programs: Program[]; channels: Map<number | string, ChannelInfo>; state: State }>();
const days = computed(() => Array.from({ length: 7 }, (_, i) => {
  const date = addDays(props.state.date, i);
  const list = props.programs.filter((p) => dayOf(p.start) === date)
    .sort((a, b) => a.start - b.start || Number(a.ch_id) - Number(b.ch_id) || 0);
  return { date, list: entries(list) };
}));
const start = (program: Program, date: string) => {
  const { hour, minute } = clock(program.start, date);
  return { band: `h${hour % 24}`, text: `${two(hour)}:${two(minute)}` };
};
</script>

<template>
  <div class="week" tabindex="0" role="region" aria-label="週間の放送予定">
    <section v-for="day in days" :key="day.date">
      <h2 :class="[`wday${weekday(day.date)}`, { today: day.date === dayOf(now) }]">
        <NavLink :to="href({ ...state, view: 'grid', date: day.date })">{{ label(day.date) }}</NavLink>
      </h2>
      <ol v-if="day.list.length" class="entries">
        <li v-for="{ program: p, others, more } in day.list" :key="programKey(p)"
          :class="[`cat${p.cat ?? 0}`, { 'on-air': now >= p.start && now < p.end, ended: now >= p.end, selected: selection?.key === programKey(p) }]">
          <time :class="start(p, day.date).band">{{ start(p, day.date).text }}</time>
          <div>
            <ProgramLink :program="p" :channel="channels.get(p.ch_id)">{{ titleOf(p) }}</ProgramLink>
            <span v-if="p.count" class="count"> #{{ p.count }}</span>
            <FlagTags :flag="p.flag" :comment="p.comment" />
            <DelayTag :offset="p.offset" />
            <RelayTag :program="p" />
            <small v-if="channels.get(p.ch_id)">
              <img v-if="channels.get(p.ch_id)!.logo" :src="channels.get(p.ch_id)!.logo!" alt="" width="25" height="15" decoding="async">{{ channels.get(p.ch_id)!.name }}
              <span v-if="more" :title="channelNames({ program: p, others, more }, channels)"> ほか{{ more }}局</span>
            </small>
            <small v-if="noteText(p.comment)" class="comment">{{ noteText(p.comment) }}</small>
          </div>
        </li>
      </ol>
      <p v-else class="empty">登録なし</p>
    </section>
  </div>
</template>
