<script setup lang="ts">
import { computed, shallowRef, watch } from 'vue';
import { day, dayOf, parseComment } from '../lib/layout';
import { episodeRows, stationRuns } from '../lib/summary';
import type { ApiProgram, TitleDetail } from '../lib/types';
import { open } from '../composables/panel';
import BroadcastList from './BroadcastList.vue';
import FlagTags from './FlagTags.vue';
import Notices from './Notices.vue';
import RichText from './RichText.vue';
import WikiLines from './WikiLines.vue';

// 作品の詳しい情報。詳細パネルと作品ページで使う。
const props = defineProps<{ title: TitleDetail; programs: ApiProgram[]; names: Map<number, string>; inPanel?: boolean; station?: string }>();

// 本家の見出しは「オープニングテーマ」と「オープニング2「曲名」」の両方がある。
const SONG = /^(オープニング|エンディング|主題歌|挿入歌|挿入曲)/;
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
const reading = computed(() => [props.title.yomi, props.title.en].filter(Boolean).join(' / '));
const runs = computed(() => stationRuns(props.programs));
const episodes = computed(() => episodeRows(props.title.subtitles, props.programs));
const facts = computed(() => {
  const main = runs.value.find((r) => !r.rerun && props.names.get(r.ch_id) === props.title.first_channel) ?? runs.value[0];
  const stations = new Set(props.programs.map((p) => p.ch_id)).size;
  return ([
    ['区分', CATEGORY[props.title.category ?? 0]],
    ['放送期間', period.value],
    ['放送枠', main && `${main.slot} ${props.names.get(main.ch_id) ?? ''}`],
    ['初回局', props.title.first_channel],
    ['話数', episodes.value.length && `${episodes.value.at(-1)!.count}話`],
    ['放送局', stations && `${stations}局`],
    ['略称', props.title.short_title],
    ['本家順位', props.title.rank && `${props.title.rank}位`],
  ] as const).filter(([, value]) => value);
});
// 「wikipedia:語」は本家の決まりで Wikipedia への案内。
const keywords = computed(() => props.title.keywords.split(',').map((k) => k.trim()).filter(Boolean).map((word) => {
  const page = /^wikipedia:(.+)$/i.exec(word)?.[1];
  return page ? { text: `Wikipedia: ${page}`, url: `https://ja.wikipedia.org/wiki/${encodeURIComponent(page)}` }
    : { text: word.replace(/^legwork:/i, '') };
}));
const date = (ms: number) => day(ms);
const span = (from: number | null, to: number | null) => (from === null ? '' : from === to ? `#${from}` : `#${from}〜${to}`);
const when = (r: TitleDetail['related'][number]) => (r.first_year ? `${r.first_year}年${r.first_month ? `${r.first_month}月` : ''}` : '');

function related(event: MouseEvent, r: TitleDetail['related'][number]) {
  if (props.inPanel) open(event, { key: '', tid: r.tid, title: r.title, channel: '', sub: '', note: '', flag: 0, time: when(r) });
}
</script>

<template>
  <template v-if="!inPanel">
    <p v-if="reading" class="reading">{{ reading }}</p>
    <dl v-if="facts.length" class="overview">
      <div v-for="[name, value] in facts" :key="name"><dt>{{ name }}</dt><dd>{{ value }}</dd></div>
    </dl>
    <p class="links source"><span v-for="(link, i) in links" :key="i"><RichText :parts="[link]" /></span></p>
  </template>
  <Notices :programs="programs" :names="names" :station="station" />
  <template v-if="upcoming.length">
    <h3>これからの放送</h3>
    <BroadcastList :programs="upcoming" :names="names" />
  </template>

  <details v-if="past.length" open>
    <summary>過去の放送 ({{ past.length }})</summary>
    <BroadcastList :programs="all ? past : past.slice(0, 15)" :names="names" />
    <button v-if="!all && past.length > 15" type="button" class="more-button" @click="all = true">残り {{ past.length - 15 }} 件を表示</button>
  </details>

  <details v-if="episodes.length" open>
    <summary>サブタイトル ({{ episodes.length }})</summary>
    <table class="data episodes">
      <thead><tr><th>#</th><th>サブタイトル</th><th>初回放送</th><th class="wide">最初の局</th><th class="wide">局数</th></tr></thead>
      <tbody>
        <tr v-for="e in episodes" :key="e.count">
          <td>{{ e.count }}</td>
          <td>{{ e.subtitle }}</td>
          <td>{{ e.first === undefined ? '' : date(e.first) }}</td>
          <td class="wide">{{ e.ch_id === undefined ? '' : names.get(e.ch_id) }}</td>
          <td class="wide">{{ e.stations || '' }}</td>
        </tr>
      </tbody>
    </table>
  </details>

  <details v-if="runs.length" open>
    <summary>局ごとの放送 ({{ runs.length }})</summary>
    <table class="data runs">
      <thead><tr><th>局</th><th>放送枠</th><th>開始</th><th class="wide">最終</th><th>話数</th></tr></thead>
      <tbody>
        <tr v-for="r in runs" :key="`${r.ch_id} ${r.rerun}`">
          <td><RouterLink :to="`/channels/${r.ch_id}/${dayOf(r.first)}`">{{ names.get(r.ch_id) }}</RouterLink><FlagTags v-if="r.rerun" :flag="8" /></td>
          <td>{{ r.slot }}</td>
          <td>{{ date(r.first) }}</td>
          <td class="wide">{{ date(r.last) }}</td>
          <td>{{ span(r.from, r.to) }}</td>
        </tr>
      </tbody>
    </table>
  </details>

  <p v-if="inPanel && reading" class="reading">{{ reading }}</p>
  <template v-if="inPanel">
    <dl v-if="facts.length" class="overview">
      <div v-for="[name, value] in facts" :key="name"><dt>{{ name }}</dt><dd>{{ value }}</dd></div>
    </dl>
    <p class="links source"><span v-for="(link, i) in links" :key="i"><RichText :parts="[link]" /></span></p>
  </template>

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
  <!-- 主題歌は曲名と歌を並べ、作詞などは開くと出る。 -->
  <details v-if="songs.length" :open="songs.length <= 8">
    <summary>主題歌・挿入歌 ({{ songs.length }})</summary>
    <details v-for="(song, i) in songs" :key="i" class="song">
      <summary><span>{{ song.title }}</span><small v-if="song.singer"><RichText :parts="song.singer.value!" /></small></summary>
      <WikiLines :lines="song.lines" />
    </details>
  </details>
  <details v-for="(section, i) in credits" :key="`c${i}`" class="credit" open>
    <summary>{{ section.title }}</summary>
    <WikiLines :lines="section.lines" />
  </details>
  <details v-for="(section, i) in others" :key="`o${i}`">
    <summary>{{ section.title || '解説' }}</summary>
    <WikiLines :lines="section.lines" />
  </details>
  <p v-if="keywords.length" class="keywords"><span v-for="(word, i) in keywords" :key="i"><RichText :parts="[word]" /></span></p>
</template>
