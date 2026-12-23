<script setup lang="ts">
import { computed, shallowRef, watch } from 'vue';
import { day, parseComment } from '../lib/layout';
import type { ApiProgram, TitleDetail } from '../lib/types';
import { open } from '../composables/panel';
import BroadcastList from './BroadcastList.vue';
import RichText from './RichText.vue';
import WikiLines from './WikiLines.vue';

// 作品の詳しい情報。詳細パネルと作品ページで使う。
const props = defineProps<{ title: TitleDetail; programs: ApiProgram[]; names: Map<number, string>; inPanel?: boolean }>();

const SONG = /^(オープニングテーマ|エンディングテーマ|主題歌|挿入歌|挿入曲)/;
const CATEGORY: Record<number, string> = { 1: 'アニメ', 10: 'アニメ', 7: 'OVA', 5: 'アニメ関連', 4: '特撮', 8: '映画', 3: 'テレビ', 2: 'ラジオ' };

const now = Date.now();
const upcoming = computed(() => props.programs.filter((p) => Date.parse(p.end) > now).slice(0, props.inPanel ? 8 : 50));
// 新しい順に並べ、多い作品は押すと残りを出す。
const past = computed(() => props.programs.filter((p) => Date.parse(p.end) <= now).reverse());
const all = shallowRef(false);
watch(() => props.title.tid, () => (all.value = false));

const sections = computed(() => parseComment(props.title.comment));
const songs = computed(() => sections.value.filter((s) => SONG.test(s.title)).map((song) => ({
  ...song,
  // 「編曲・歌」のようにまとめた項目もある。
  singer: song.lines.find((line) => line.key?.split('・').some((part) => part.startsWith('歌'))),
})));
const credits = computed(() => ['キャスト', 'スタッフ'].flatMap((heading) => sections.value.filter((s) => s.title === heading)));
const others = computed(() => sections.value.filter((s) => !['リンク', 'キャスト', 'スタッフ'].includes(s.title) && !SONG.test(s.title)));

const links = computed(() => {
  const list = sections.value.filter((s) => s.title === 'リンク').flatMap((s) => s.lines)
    .flatMap((line) => line.text ?? line.value ?? []).filter((part) => part.url);
  list.push({ text: 'しょぼいカレンダー', url: `https://cal.syoboi.jp/tid/${props.title.tid}` });
  if (props.title.annict_id) list.push({ text: 'Annict', url: `https://annict.com/works/${props.title.annict_id}` });
  return list;
});
const period = computed(() => {
  const { first_year: y, first_month: m, first_end_year: ey, first_end_month: em } = props.title;
  if (!y) return '';
  return `${y}年${m ?? ''}${m ? '月' : ''}〜${ey ? `${ey}年${em ?? ''}${em ? '月' : ''}` : ''}`;
});
const facts = computed(() => [CATEGORY[props.title.category ?? 0], period.value, props.title.first_channel].filter(Boolean).join(' ・ '));
const reading = computed(() => [props.title.yomi, props.title.en].filter(Boolean).join(' / '));
// 各話には、登録されている中で最初の放送日を添える。
const first = computed(() => {
  const map = new Map<number, string>();
  for (const p of props.programs) if (p.count && !map.has(p.count)) map.set(p.count, p.start);
  return map;
});
const when = (r: TitleDetail['related'][number]) => (r.first_year ? `${r.first_year}年${r.first_month ? `${r.first_month}月` : ''}` : '');

function related(event: MouseEvent, r: TitleDetail['related'][number]) {
  if (props.inPanel) open(event, { key: '', tid: r.tid, title: r.title, channel: '', sub: '', note: '', flag: 0, time: when(r) });
}
</script>

<template>
  <p v-if="facts" class="facts">{{ facts }}</p>
  <p v-if="reading" class="reading">{{ reading }}</p>
  <p class="links source"><span v-for="(link, i) in links" :key="i"><RichText :parts="[link]" /></span></p>

  <details v-if="title.related.length" open>
    <summary>シリーズ・関連作品 ({{ title.related.length }})</summary>
    <ul>
      <li v-for="r in title.related" :key="r.tid">
        <RouterLink v-slot="{ href, navigate }" :to="`/titles/${r.tid}`" custom>
          <a :href="href" @click="inPanel ? related($event, r) : navigate($event)">{{ r.title }}</a>
        </RouterLink>
        <template v-if="when(r)"> ({{ when(r) }})</template>
      </li>
    </ul>
  </details>
  <template v-if="upcoming.length">
    <h3>これからの放送</h3>
    <BroadcastList :programs="upcoming" :names="names" />
  </template>
  <details v-if="past.length" open>
    <summary>過去の放送 ({{ past.length }})</summary>
    <BroadcastList :programs="all ? past : past.slice(0, 15)" :names="names" />
    <button v-if="!all && past.length > 15" type="button" class="more-button" @click="all = true">残り {{ past.length - 15 }} 件を表示</button>
  </details>

  <!-- 主題歌は曲名と歌を並べ、作詞などは開くと出る。 -->
  <details v-if="songs.length" :open="songs.length <= 8">
    <summary>主題歌・挿入歌 ({{ songs.length }})</summary>
    <details v-for="(song, i) in songs" :key="i" class="song">
      <summary><span>{{ song.title }}</span><small v-if="song.singer"><RichText :parts="song.singer.value!" /></small></summary>
      <WikiLines :lines="song.lines" />
    </details>
  </details>
  <details v-for="(section, i) in credits" :key="`c${i}`" open>
    <summary>{{ section.title }}</summary>
    <WikiLines :lines="section.lines" />
  </details>
  <details v-for="(section, i) in others" :key="`o${i}`">
    <summary>{{ section.title || '解説' }}</summary>
    <WikiLines :lines="section.lines" />
  </details>
  <details v-if="title.subtitles.length">
    <summary>サブタイトル ({{ title.subtitles.length }})</summary>
    <ul>
      <li v-for="s in title.subtitles" :key="s.count">
        #{{ s.count }} {{ s.subtitle }}<template v-if="first.get(s.count)"> ({{ day(Date.parse(first.get(s.count)!)) }})</template>
      </li>
    </ul>
  </details>
</template>
