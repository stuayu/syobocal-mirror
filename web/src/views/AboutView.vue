<script setup lang="ts">
import { onMounted, shallowRef } from 'vue';
import PageLayout from '../components/PageLayout.vue';
import { useTitle } from '../composables/page';
import { cached } from '../lib/api';
import { addDays, dayOf, weekday } from '../lib/layout';

useTitle(() => 'このサイト');
const done = shallowRef<boolean | null>(null);
onMounted(() => cached<{ full_sync_done: boolean }>('/api/v1/meta.json').then((m) => (done.value = m.full_sync_done)).catch(() => {}));

const today = dayOf(Date.now());
const monday = addDays(today, -((weekday(today) + 6) % 7));
const examples = ['index.json', 'meta.json', 'titles.json', 'titles/chunks.json', 'seasons.json', `weeks/${monday}.json`, 'titles/1.json',
  'titles/1/programs.json', 'channels.json', `days/${today}.json`, `channels/1/days/${today}.json`];
const compat = ['/db.php?Command=ChGroupLookup', '/db.php?Command=TitleLookup&TID=1'];
</script>

<template>
  <PageLayout>
    <h1>このサイトについて</h1>
    <p>番組暦は、<a href="https://cal.syoboi.jp/" rel="noopener noreferrer">しょぼいカレンダー</a> の公開 API から取得したデータを表示する<strong>非公式のミラー</strong>です。本家の運営者とは関係ありません。データの修正は本家で行ってください。</p>
    <p>画像、ユーザーの投稿、録画予約などの機能はありません。</p>
    <p v-if="done !== null">全件の取り込み: {{ done ? '完了' : '進行中 (一部の作品・放送がまだありません)' }}</p>
    <h2>JSON API (推奨)</h2>
    <p>問い合わせ文字列を使わず、URL だけで内容が決まります。キャッシュが効くので、機械的に取得する場合はこちらを使ってください。<code>meta.json</code> の <code>updated_at</code> が変わらなければ、取り直す必要はありません。</p>
    <ul>
      <li v-for="path in examples" :key="path"><a :href="`/api/v1/${path}`">/api/v1/{{ path }}</a></li>
    </ul>
    <h2>互換 API</h2>
    <p><code>/db.php</code> で <code>TitleLookup</code> / <code>ProgLookup</code> / <code>ChLookup</code> / <code>ChGroupLookup</code> に対応しています。</p>
    <ul>
      <li v-for="url in compat" :key="url"><a :href="url">{{ url }}</a></li>
    </ul>
    <p>結果はキャッシュしてください。短時間の大量アクセスは制限されます。</p>

    <h2>系列局の表示と Annict へのリンク</h2>
    <p>本家に登録の無い地方局には、NHK の番組と、系列 3 局以上で同時に放送される番組を「系列」の印を付けて表示します。推定なので、実際の放送は局の番組表で確認してください。</p>
    <p>「Annict」の印の番組は、<a href="https://annict.com/" rel="noopener noreferrer">Annict</a> に登録されている地方局の放送予定です。</p>
    <p>Annict の作品 ID は <a href="https://github.com/kawaiioverflow/arm" rel="noopener noreferrer">kawaiioverflow/arm</a> (MIT License) の対応表を使っています。</p>
    <h2>連絡先</h2>
    <p>X (Twitter): <a href="https://x.com/stuayu_" rel="noopener noreferrer">@stuayu_</a></p>
    <p><a href="https://github.com/stuayu/syobocal-mirror" rel="noopener noreferrer">ソースコード</a></p>
  </PageLayout>
</template>
