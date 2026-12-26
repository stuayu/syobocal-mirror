<script setup lang="ts">
import { selection } from '../composables/panel';
import { now } from '../composables/page';
import { noteText, type Placed } from '../lib/layout';
import { programKey, titleOf, two } from '../lib/present';
import type { ChannelInfo, Program } from '../lib/types';
import DelayTag from './DelayTag.vue';
import FlagTags from './FlagTags.vue';
import ProgramLink from './ProgramLink.vue';
import RelayTag from './RelayTag.vue';

defineProps<{ item: Placed<Program>; channel?: ChannelInfo; showChannel?: boolean; more?: number; names?: string }>();
</script>

<template>
  <ProgramLink :program="item.program" :channel="channel" class="cell"
    :class="[`cat${item.program.cat ?? 0}`, {
      first: (item.program.flag ?? 0) & 2, 'on-air': now >= item.program.start && now < item.program.end,
      selected: selection?.key === programKey(item.program),
    }]"
    :style="{ '--s': item.start, '--d': item.length, '--l': item.lane, '--n': item.lanes }">
    <b>{{ two(new Date(item.program.start).getUTCMinutes()) }}</b>{{ ' ' }}<DelayTag :offset="item.program.offset" /><RelayTag :program="item.program" /><FlagTags :flag="item.program.flag" :comment="item.program.comment" />{{ titleOf(item.program) }}
    <small v-if="showChannel">
      <img v-if="channel?.logo" :src="channel.logo" alt="" width="25" height="15" decoding="async">{{ channel?.name }}
      <span v-if="more" :title="names">ほか{{ more }}局</span>
    </small>
    <small v-else-if="item.program.subtitle">{{ item.program.subtitle }}</small>
    <small v-if="noteText(item.program.comment)" class="comment">{{ noteText(item.program.comment) }}</small>
  </ProgramLink>
</template>
