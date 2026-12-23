<script setup lang="ts">
import { computed, shallowRef, watch } from 'vue';
import { dateTime, noteParts } from '../lib/layout';
import { notices } from '../lib/summary';
import type { ApiProgram } from '../lib/types';
import DelayTag from './DelayTag.vue';
import RichText from './RichText.vue';

// 放送ごとに変わる情報 (繰り下げ・コメント)。過去の分も出す。
const props = defineProps<{ programs: ApiProgram[]; names: Map<number, string>; station?: string }>();
// 詳細を開いた局の分を先に出す (その中は新しい順のまま)。
const data = computed(() => {
  const { shifted, notes } = notices(props.programs);
  const own = (p: ApiProgram) => Number(props.names.get(p.ch_id) === props.station);
  return { shifted: shifted.sort((a, b) => own(b) - own(a)), notes: notes.sort((a, b) => own(b.latest) - own(a.latest)) };
});
const all = shallowRef(false);
watch(() => props.programs, () => (all.value = false));
const shown = <T,>(list: T[]) => (all.value ? list : list.slice(0, 6));
const hidden = computed(() => Math.max(0, data.value.shifted.length - 6) + Math.max(0, data.value.notes.length - 6));
</script>

<template>
  <details v-if="data.shifted.length" open>
    <summary>繰り下げ・繰り上げ ({{ data.shifted.length }})</summary>
    <ul class="notices">
      <li v-for="p in shown(data.shifted)" :key="`${p.pid}`">
        <DelayTag :offset="p.offset" /> {{ dateTime(Date.parse(p.start)) }} {{ names.get(p.ch_id) }}<template v-if="p.count"> #{{ p.count }}</template>
        <div v-if="p.comment" class="comment"><RichText :parts="noteParts(p.comment)" /></div>
      </li>
    </ul>
  </details>
  <details v-if="data.notes.length" open>
    <summary>放送コメント ({{ data.notes.length }})</summary>
    <ul class="notices">
      <li v-for="n in shown(data.notes)" :key="n.text" :class="{ important: n.important }">
        <RichText :parts="noteParts(n.latest.comment)" />
        <small>{{ dateTime(Date.parse(n.latest.start)) }} {{ names.get(n.latest.ch_id) }}<template v-if="n.latest.count"> #{{ n.latest.count }}</template><template v-if="n.total > 1"> ほか {{ n.total - 1 }} 件</template></small>
      </li>
    </ul>
  </details>
  <button v-if="hidden && !all" type="button" class="more-button" @click="all = true">残り {{ hidden }} 件を表示</button>
</template>
