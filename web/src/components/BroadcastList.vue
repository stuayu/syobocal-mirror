<script setup lang="ts">
import { dateTime, noteParts, noteText } from '../lib/layout';
import type { ApiProgram } from '../lib/types';
import DelayTag from './DelayTag.vue';
import FlagTags from './FlagTags.vue';
import RichText from './RichText.vue';

defineProps<{ programs: ApiProgram[]; names: Map<number, string> }>();
</script>

<template>
  <ul>
    <li v-for="p in programs" :key="p.pid">
      {{ dateTime(Date.parse(p.start)) }} {{ names.get(p.ch_id) }}<template v-if="p.count"> #{{ p.count }}</template> {{ p.special ? p.title : p.subtitle }}
      <FlagTags :flag="p.flag" :comment="p.comment" />
      <DelayTag :offset="p.offset" />
      <div v-if="noteText(p.comment)" class="comment"><RichText :parts="noteParts(p.comment)" /></div>
    </li>
  </ul>
</template>
