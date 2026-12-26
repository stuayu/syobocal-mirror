<script setup lang="ts">
import { computed } from 'vue';
import { channelNames, entries } from '../composables/group';
import { selection } from '../composables/panel';
import { now } from '../composables/page';
import { clock, noteParts, noteText } from '../lib/layout';
import { programKey, titleOf, two } from '../lib/present';
import type { ChannelInfo, Program } from '../lib/types';
import DelayTag from './DelayTag.vue';
import FlagTags from './FlagTags.vue';
import ProgramLink from './ProgramLink.vue';
import RelayTag from './RelayTag.vue';
import RichText from './RichText.vue';

// 1 日分の一覧。放送表の「一覧」と放送局のページで使う。
const props = defineProps<{ programs: Program[]; channels: Map<number | string, ChannelInfo>; date: string; hideChannel?: boolean }>();
const sorted = computed(() => [...props.programs].sort((a, b) => a.start - b.start || Number(a.ch_id) - Number(b.ch_id) || 0));
const rows = computed(() => entries(sorted.value));
const time = (program: Program) => {
  const { hour, minute } = clock(program.start, props.date);
  return `${two(hour)}:${two(minute)}`;
};
</script>

<template>
  <ol class="programs">
    <li v-for="{ program: p, others, more } in rows" :key="programKey(p)" :class="{ 'on-air': now >= p.start && now < p.end, selected: selection?.key === programKey(p) }">
      <time>{{ time(p) }}</time>
      <div>
        <p class="name">
          <ProgramLink :program="p" :channel="channels.get(p.ch_id)">{{ titleOf(p) }}</ProgramLink>
          <span v-if="p.count" class="count"> 第{{ p.count }}回</span>
          <FlagTags :flag="p.flag" :comment="p.comment" />
          <DelayTag :offset="p.offset" />
          <RelayTag :program="p" />
        </p>
        <p v-if="p.subtitle" class="sub">{{ p.subtitle }}</p>
        <p v-if="noteText(p.comment)" class="note clamp"><RichText :parts="noteParts(p.comment)" /></p>
        <p v-if="!hideChannel" class="channel">
          <RouterLink v-if="typeof p.ch_id === 'number'" :to="`/channels/${p.ch_id}/${date}`">{{ channels.get(p.ch_id)?.name }}</RouterLink>
          <template v-else>{{ channels.get(p.ch_id)?.name }}</template>
          <span v-if="more" :title="channelNames({ program: p, others, more }, channels)"> ほか{{ more }}局</span>
        </p>
      </div>
    </li>
  </ol>
</template>
