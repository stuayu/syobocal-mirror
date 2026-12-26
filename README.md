# 番組暦 (bangumi-goyomi)

[しょぼいカレンダー](https://cal.syoboi.jp/) の非公式ミラーです。作品と放送予定を自前の DB に取り込み、テレビの番組表のような画面と、本家互換の API、キャッシュしやすい JSON API で提供します。
サーバは Go、画面は Vue 3 + TypeScript、DB は PostgreSQL 19 です。Docker Compose (または podman-compose) で Linux に置きます。

## 主な機能

- 放送表: 週間 / 時間軸 / 番組表 / 一覧。地デジ・BS・CS・ネット・ラジオと地域の切り替え
- 番組を押すと右側に詳細 (あらすじ、サブタイトル、過去の放送、関連作品、主題歌、キャスト、スタッフ、本家と Annict へのリンク)
- 放送の繰り下げ・繰り上げと、局ごとのコメントの表示
- 本家に登録の無い地方局を、Annict の放送予定と系列局の同時放送で補完
- 本家互換の `db.php` と、CDN でキャッシュしやすい `/api/v1/`
- Cookie を使わず、ブラウザ側の描画と Service Worker でサーバの負荷を抑える

## 必要なもの

- Docker Compose または podman-compose
- 本家へのアクセスに付ける User-Agent (アプリ名・版と、連絡先が分かる案内ページの URL)
- 任意: Annict の個人用アクセストークン (読み取り)、Cloudflare Tunnel、局情報を取り出せる EPGStation ([stuayu/EPGStation](https://github.com/stuayu/EPGStation))

## 起動

```sh
cp .env.example .env      # DB のパスワード 3 つと SYNC_USER_AGENT を設定
chmod 600 .env
# LAN や手元から開く場合 (podman-compose も同じ指定)
docker compose -f compose.yaml -f compose.lan.yaml up -d --build
docker compose logs -f sync       # 取り込みの進み具合
```

`http://127.0.0.1:3000/` で開きます。初回は全件を取り込むため時間がかかります (本家への負荷を抑えるため、5 秒以上の間隔で直列に取得します)。中断しても続きから再開します。

## 環境変数

`.env` に書きます (`.env` は Git に含めません)。

| 名前 | 既定 | 内容 |
|---|---|---|
| `DB_PASSWORD` | (必須) | PostgreSQL のパスワード。例: `openssl rand -hex 24` |
| `DB_WEB_PASSWORD` | (必須) | 画面用の読み取り専用の利用者 |
| `DB_SYNC_PASSWORD` | (必須) | 同期用の利用者 |
| `SYNC_USER_AGENT` | (必須) | 本家へ送る User-Agent。アプリ名・版と連絡先の URL |
| `SYNC_INTERVAL_SECONDS` | `5` | 本家への要求の間隔。1 未満は 1 になる |
| `WEB_BIND` | `127.0.0.1` | Web を待ち受けるアドレス (`compose.lan.yaml` を重ねたときだけ) |
| `WEB_PORT` | `3000` | Web を待ち受けるポート |
| `RATE_LIMIT_PER_MINUTE` | `600` | 接続元ごとの 1 分あたりの上限。asset とロゴは数えない |
| `SITE_URL` | 空 | 公開する URL。canonical とサイトマップに使う |
| `TUNNEL_TOKEN` | 空 | Cloudflare Tunnel のトークン |
| `SHOW_LOGOS` | `1` | `0` で放送局ロゴを表示しない |
| `DEFAULT_AREA` | 空 (全局) | トップページの区分や地域。`kanto` `akita` `fukushima` `miyagi` `bs` `cs` `net` `radio` など |
| `PG_SHARED_BUFFERS` | `256MB` | PostgreSQL の共有バッファ |
| `PG_EFFECTIVE_CACHE_SIZE` | `1GB` | PostgreSQL がキャッシュに使えると見なす量 |
| `WEB_MEMORY` / `SYNC_MEMORY` / `DB_MEMORY` | `512m` / `512m` / `1g` | コンテナのメモリ上限 |
| `ARM_URL` | arm の `arm.json` | Annict の作品 ID の対応表の取得元。空にすると取得しない |
| `EPGSTATION_URLS` | 空 | 番組表を読み取る [EPGStation](https://github.com/stuayu/EPGStation) (カンマ区切り)。空なら取り込まない |
| `ANNICT_TOKEN` | 空 | Annict のトークン。空なら地方局の放送予定を取得しない |
| `ANNICT_INTERVAL_SECONDS` | `3` | Annict への要求の間隔 |

## 同期の内容

| 内容 | 頻度 |
|---|---|
| 作品・放送予定の差分 (LastUpdate) | 約 30 分ごと |
| 過去 14 日〜先 60 日の放送の取り直し、放送局と局グループ | 1 日 1 回 |

対象は `db.php` で取得できるデータです。画像、投稿、録画予約などは含みません。本家で削除された作品や、取り直し期間の外の放送予定の削除は反映されません。

## 画面

| URL | 内容 |
|---|---|
| `/`, `/week/:date` | 週間の放送表 |
| `/week/:date/time` | 時間軸の週間番組表 (現在時刻の線) |
| `/schedule/:date` | 1 日の番組表 (局 × 時間) |
| `/schedule/:date/list` | 1 日の一覧 |
| `/titles`, `/titles/:tid` | 作品の検索と詳細 |
| `/titles/season/:year/:season` | 季節ごとの作品 |
| `/channels`, `/channels/:ch_id/:date` | 放送局と局ごとの放送 |
| `/about` | 出典と使い方 |

- 放送表の URL の末尾 (時間軸では `/time` の前) に `/areas/:area` を付けると、区分や地域で絞れます。
- 放送日は 5:00 から翌 4:59 までで、深夜は 25:30 のように表示します。時刻は日本時間、日付の書式はブラウザの言語に合わせます。
- 放送表はブラウザ側で描画し、Service Worker で保存します (HTTPS か localhost が必要)。更新後は一度再読み込みが必要なことがあります。
- キーボード: `[` `]` または左右キーで前後の日・週へ移動、`Esc` で詳細を閉じる。

## 互換 API

`/db.php` が `TitleLookup` / `ProgLookup` / `ChLookup` / `ChGroupLookup` に対応します。
EPGStation からは `config.yml` の `metadataDefaults.endpoints.syobocal` (または設定画面の接続先) を `https://<公開先>/db.php` にします。

## JSON API (`/api/v1/`)

機械的な大量アクセスを低負荷でさばくための API です。新しく作るクライアントはこちらを使います。

| URL | 内容 | CDN 保持 |
|---|---|---|
| `meta.json` | データの更新時刻。まずこれを見て、変わったときだけ取り直す | 1 分 |
| `titles.json` | 全作品の ID・タイトル・略称・よみ・放送開始年・更新日時 | 1 時間 |
| `titles/:tid.json` | 作品の詳細とサブタイトル | 1 時間 |
| `titles/:tid/programs.json` | 作品の放送予定 | 10 分 |
| `channels.json` | 放送局と局グループ | 6 時間 |
| `stations.json` | 放送波の局情報とロゴ (直近 4 週間の放送数 `recent_broadcasts` を含む) | 6 時間 |
| `master.json` | 画面の描画に使う局・区分・地域の一覧 | 1 時間 |
| `days/:date.json` | 放送日 (5:00〜翌 4:59) の放送 | 今日以降 5 分 / 過去 1 日 |
| `channels/:ch_id/days/:date.json` | 局ごとの放送日 | 同上 |
| `index.json` | エンドポイントの一覧 | 1 日 |
| `titles/chunks.json` | 作品を TID 500 件ごとに分けた区分の一覧 (件数と最終更新) | 10 分 |
| `titles/chunks/:chunk.json` | 区分内の作品 | 1 時間 |
| `titles/chunks/:chunk/details.json` | 区分内の作品の略称・英題・別名・サブタイトル (辞書作り用) | 10 分 |
| `seasons.json` | 作品のある年と季節、件数 | 6 時間 |
| `seasons/:year/:season.json` | 季節の作品 | 今年 1 時間 / 過去の年 1 日 |
| `weeks/:date.json` | 月曜からの 7 日分 (月曜以外は月曜へ 301) | 今週以降 5 分 / 過去 1 日 |
| `channels/:ch_id/weeks/:date.json` | 局ごとの 7 日分 | 同上 |
| `areas/:area/days/:date.json` | 地域・区分の放送日 (本家に局のある放送だけ) | 今日以降 5 分 / 過去 1 日 |
| `updates/:date.json` | その日に更新された作品と放送 (削除の印を含む) | 当日 5 分 / 過去 1 日 |

- 問い合わせ文字列を付けると、DB に触れず正規の URL へ 301 で送ります。
- `ETag` は内容から作るので、同期のあとも内容が変わらなければ `If-None-Match` に 304 で応えます。
- 全作品を手元に持つ場合は、`titles.json` を取り直すより、`titles/chunks.json` の `last_update` と件数を見て、変わった区分だけ取るほうが軽くなります。
- CDN を通らなかった同じ内容の要求は、アプリ内のキャッシュから返します (db.php と画面も同じ)。

## 放送局の情報とロゴ

**画面に出す局名とロゴは、公開されているものだけを使います。**

- 局ロゴ: [KonomiTV](https://github.com/tsukumijima/KonomiTV) に同梱のもの (`third_party/konomitv/`)。NHK の地上波は全国共通のロゴです。専用のロゴが無いサブチャンネルはメインチャンネルのロゴを使い、正方形の画像は上下の余白を切って長方形で表示します。
- 局名: KonomiTV の局名一覧を使い、無ければ本家の局名を使います。どちらにも無い局は載せません (ケーブルテレビの自主放送など)。

本家の放送局データは、地方局やリモコン番号が欠けています。放送波から取得した情報を持つ EPGStation があれば、局の番号・地域・系列を補えます。放送波の局名は本家の局との対応づけにだけ使い、ロゴは取り出しません。

```sh
# data/stations/ に書き出す (EPGStation は読み取りのみ)
docker compose run --rm --no-deps --user "$(id -u)" -v ./data/stations:/app/data/stations sync export-stations http://<EPGStation>:8888
docker compose restart sync      # 取り込み (すぐ反映するなら docker compose run --rm sync stations)
```

- 本家の局との対応は `config/channel_map.json` と、局名の一致で決めます。同名が複数ある場合は対応づけません。
- 本家に無い局は「予定の登録なし」として載せます。他局の予定で補うことはしません。
- 本家で空欄の番組表上の名称・リモコン番号・局グループを埋め、network/service ID・地域・系列を足します。本家に無い局は ChID 1000000 以降で追加します。これらは `db.php` の `ChLookup` と `/api/v1/channels.json` にも出ます。
- ロゴは各放送局の著作物・商標です (KonomiTV の MIT ライセンスは利用を許可するものではありません)。公開サイトでの掲載が問題になる場合は `SHOW_LOGOS=0` にします。`data/` は Git に含めません。

## 番組表からの取り込み

`EPGSTATION_URLS` を指定すると、6 時間ごとに各 EPGStation の 8 日分の番組表を読み、アニメの番組を放送中の作品に題名で対応づけます (`goyomi epg`)。

- 保存するのは作品・局・時刻だけです。番組名や概要は保存せず、公開 API にも含めません (画面の地域の表示だけに使います)。
- 本家に同じ局・作品の予定があれば、本家を優先します。番組表の予定がある局には「系列」の推定をしません。
- 題名の照合は推定で、誤りや取りこぼしがあります。
- 受信している局だけが対象です。過去の分は、取り込みを始めてからの 35 日分が残ります。

## 追加の局ロゴ

放送波にロゴの無い配信・ラジオの局は、`config/channel_logos.json` の取得元から週 1 回取り込みます (`goyomi logos`)。ロゴは各社の商標です。`SHOW_LOGOS=0` でまとめて消えます。

## Annict 連携

- 作品 ID の対応表は [kawaiioverflow/arm](https://github.com/kawaiioverflow/arm) (MIT) を週 1 回取り込みます (`goyomi annict`)。
- 本家に登録の無い地方局は、Annict の放送予定 (`Annict` の印) と、系列局の同時放送からの推定 (`系列` の印) で表示します。
- 放送予定は `ANNICT_TOKEN` があるときだけ、12 時間ごとに取り込みます (`goyomi annict-slots`)。要求の間隔は 3 秒です。
- [Annict の API 利用規約](https://annict.com/terms/api) は取得データの再提供を禁じています。そのため公開 API (`/api/v1`) には含めず、画面用の `/ui/areas/:area/days/:date.json` で表示に必要な分だけを返します。公開する場合は、この扱いでよいかを確認してください。
- トークンの利用回数の上限は、同じトークンを使う他のアプリと共有します。公開サーバ用には別のトークンをおすすめします。

## Cloudflare で公開する

外からの入口は Tunnel だけにします。ルーターのポート開放はしません。`compose.lan.yaml` は重ねないでください。

1. Zero Trust で Tunnel を作り、公開ホスト名の転送先を `http://web:3000` にします。
2. `.env` に `TUNNEL_TOKEN` を設定し、`docker compose --profile tunnel up -d` で起動します。LAN 公開していた場合は、先に `docker compose -f compose.yaml -f compose.lan.yaml down` で止め、ホストのファイアウォールで開けたポートも閉じます。
3. **Cache Rules を追加します。** Cloudflare は既定では HTML と `.php` をキャッシュしません。
   - 条件: Hostname が公開ホスト名で、URI Path が `/up` でない
   - Cache eligibility: Eligible for cache
   - Edge TTL: Use cache-control header if present, bypass cache if not (上書きすると、古い内容を返す指定が無効になります)
   - Browser TTL: Respect origin TTL
4. URI Path が `/api/v1/` で始まるものには、Cache key で問い合わせ文字列を無視する設定も加えます (設定できるプランの場合)。
5. Always Online は無効にします (有効だと `stale-if-error` が無視されます)。Always Use HTTPS と HSTS を有効にします。

ホストで別途 cloudflared を動かしている場合は、`compose.lan.yaml` を重ねて、そのトンネルに `http://127.0.0.1:3000` への経路を足し、`.env` に `TRUST_CF_CONNECTING_IP=1` を指定します。LAN でも開くときは `WEB_BIND` に LAN のアドレスを指定し、`compose.local.yaml` も重ねます (LAN から直接つなぐ人は回数制限を避けられます)。

### 自宅サーバを止めている間

エッジ向けの指定は `Cloudflare-CDN-Cache-Control` で送ります。期限が切れた内容も、サーバがエラーを返す間は最大 7 日間返せる指定です。`Cache-Control` には `s-maxage` を付けません (付けると Cloudflare はこの指定を無視します)。

**これは保証ではありません。** アクセスの少ない内容は期限内でもエッジから消えます。Tunnel が切れているときに返るかは公式資料に明記がないので、公開後に `docker compose stop web cloudflared` で確かめてください。

| 対象 | ブラウザ | エッジ |
|---|---|---|
| 画面の HTML (どの URL も同じ内容) | 5 分 | 5 分 |
| 作品の検索 (`/ui/titles.json`) | 検索 1 分 / 一覧 5 分 | 10 分 / 1 時間 |
| db.php (ProgLookup) | 1 分 | 5 分 |
| db.php (その他) | 1 分 | 1 時間 |
| CSS / JS / ロゴ | 1 年 (immutable) | 同左 |

## 保護の内容

- web は DB を読むだけの利用者、sync は表の読み書きだけの利用者で接続します。表の変更と権限の設定は、起動時に `migrate` が管理者で行います。
- コンテナは、書き込み禁止、権限の削除、メモリとプロセス数の上限を付けて動かします。
- web と DB は外へ出られないネットワークに置きます (`compose.lan.yaml` を重ねると、web は LAN 側にもつながります)。
- DB の定期的な書き出しは含まれていません。必要に応じて `pg_dump` を設定してください。

## 開発とテスト

Go 1.27、Node.js 24、PostgreSQL 19 が必要です。テストは実ネットワークに出ません。

```sh
cd web && npm ci && npm test && npm run build && cd ..
# DB を使うテストは、データベースの作成権限がある接続先を指定する (テストごとに作って消す)。未指定なら飛ばす。
TEST_DATABASE_URL="postgres://postgres@127.0.0.1:5432/postgres?sslmode=disable" go test ./...
go build ./cmd/goyomi    # web/dist を埋め込むので、画面を先に作る
```

画面を直すときは、`goyomi serve` をポート 3000 で動かしたまま `cd web && npm run dev` を使います。SQL を変えたら `sqlc generate` を実行します。

コマンドは `goyomi serve | sync | migrate | stations | export-stations | annict | annict-slots | health` です。DB の接続先は `DB_HOST` などのほか `DATABASE_URL` でも指定できます。

## ディレクトリ構成

| 場所 | 内容 |
|---|---|
| `cmd/goyomi/` | コマンドの入口 |
| `internal/server/` | 画面の配信、互換 API、JSON API、キャッシュ |
| `internal/syobocal/` | 本家の取得、取り込み、互換の XML |
| `internal/stations/`, `internal/annict/` | 局情報の補完、Annict 連携 |
| `internal/catalog/` | 系列・シリーズの判定 |
| `internal/daemon/` | 同期の常駐処理 |
| `internal/db/` | マイグレーション (goose)、SQL と sqlc の生成コード |
| `web/` | 画面 (Vue 3 + TypeScript + Vite) |
| `third_party/konomitv/` | 公開されている局名の一覧と局ロゴ |
| `config/channel_map.json` | 放送波の局と本家の局の対応 |

## 制限事項

- 「系列」の表示と、関連作品 (シリーズ) の判定は推定で、誤ることがあります。
- Annict の放送予定は局によって抜けがあり、繰り下げの情報はありません。
- 過去の放送と関連作品は、全件の取り込みが終わるまで少なくなります。
- 1〜2 文字の作品検索は、件数が多いと遅くなることがあります。

## 利用上のルール

- 本家の [bot のルール](https://docs.cal.syoboi.jp/rule/bot/) を守ってください。User-Agent には、自分の案内ページと連絡先を使ってください。
- 本家のデータの再配布条件は、公開する人が確認してください。

## 検索エンジン

作品・季節・放送局の一覧などは検索エンジンに登録できます。日付ごとの放送表と API の応答は登録されません。`SITE_URL` を設定すると `/sitemap.xml` と canonical を出力します。

## ライセンス

[MIT License](LICENSE)。`third_party/konomitv/` はそのディレクトリのライセンスに従います。放送局ロゴは各放送局の著作物・商標で、どちらのライセンスの対象でもありません。取得するデータは、しょぼいカレンダーと Annict の利用条件に従います。

## 連絡先

X (Twitter) の [@stuayu_](https://x.com/stuayu_) へお願いします。
