-- 件数が増えても索引が効くようにする。
-- +goose Up

-- 期間の重なり (db.php の Range、毎日の削除)。st_time の索引だけでは、指定より前の全件を読む。
-- GREATEST は、終了が開始より前の壊れたデータでも索引を作れるようにするため。
CREATE INDEX IF NOT EXISTS index_programs_on_period ON programs USING gist (tsrange(st_time, GREATEST(st_time, ed_time), '[]'));
-- 作品ごとの放送を時刻順に読む。
CREATE INDEX IF NOT EXISTS index_programs_on_tid_and_st_time ON programs (tid, st_time, ch_id, pid);

-- 部分一致の検索。4 列のどれかに索引が無いと、OR 全体が全件読みになる。
CREATE INDEX IF NOT EXISTS index_titles_on_short_title ON titles USING gin (short_title gin_trgm_ops);
CREATE INDEX IF NOT EXISTS index_titles_on_title_en ON titles USING gin (title_en gin_trgm_ops);
-- 同じキーワードを持つ作品 (関連作品)。
CREATE INDEX IF NOT EXISTS index_titles_on_keywords ON titles USING gin (string_to_array(keywords, ','));
-- 作品の一覧の並び順。
CREATE INDEX IF NOT EXISTS index_titles_on_newest ON titles (first_year DESC NULLS LAST, first_month DESC NULLS LAST, tid DESC);
