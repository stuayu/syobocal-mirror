-- name: SetState :exec
INSERT INTO sync_states (key, value) VALUES ($1, $2) ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value;

-- name: UpsertTitle :batchexec
INSERT INTO titles (tid, title, short_title, title_yomi, title_en, comment, cat, title_flag, first_year, first_month,
  first_end_year, first_end_month, first_ch, keywords, user_point, user_point_rank, sub_titles, last_update)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18)
ON CONFLICT (tid) DO UPDATE SET title = EXCLUDED.title, short_title = EXCLUDED.short_title, title_yomi = EXCLUDED.title_yomi,
  title_en = EXCLUDED.title_en, comment = EXCLUDED.comment, cat = EXCLUDED.cat, title_flag = EXCLUDED.title_flag,
  first_year = EXCLUDED.first_year, first_month = EXCLUDED.first_month, first_end_year = EXCLUDED.first_end_year,
  first_end_month = EXCLUDED.first_end_month, first_ch = EXCLUDED.first_ch, keywords = EXCLUDED.keywords,
  user_point = EXCLUDED.user_point, user_point_rank = EXCLUDED.user_point_rank, sub_titles = EXCLUDED.sub_titles,
  last_update = EXCLUDED.last_update;

-- name: UpsertProgram :batchexec
INSERT INTO programs (pid, tid, ch_id, st_time, ed_time, st_offset, ep_count, sub_title, prog_comment, flag, deleted, warn, revision, last_update)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
ON CONFLICT (pid) DO UPDATE SET tid = EXCLUDED.tid, ch_id = EXCLUDED.ch_id, st_time = EXCLUDED.st_time, ed_time = EXCLUDED.ed_time,
  st_offset = EXCLUDED.st_offset, ep_count = EXCLUDED.ep_count, sub_title = EXCLUDED.sub_title, prog_comment = EXCLUDED.prog_comment,
  flag = EXCLUDED.flag, deleted = EXCLUDED.deleted, warn = EXCLUDED.warn, revision = EXCLUDED.revision, last_update = EXCLUDED.last_update;

-- name: UpsertChannel :batchexec
INSERT INTO channels (ch_id, name, iepg_name, url, epg_url, comment, ch_gid, ch_number, last_update)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
ON CONFLICT (ch_id) DO UPDATE SET name = EXCLUDED.name, iepg_name = EXCLUDED.iepg_name, url = EXCLUDED.url, epg_url = EXCLUDED.epg_url,
  comment = EXCLUDED.comment, ch_gid = EXCLUDED.ch_gid, ch_number = EXCLUDED.ch_number, last_update = EXCLUDED.last_update;

-- name: UpsertGroup :batchexec
INSERT INTO channel_groups (ch_gid, name, comment, sort_order, last_update) VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (ch_gid) DO UPDATE SET name = EXCLUDED.name, comment = EXCLUDED.comment, sort_order = EXCLUDED.sort_order, last_update = EXCLUDED.last_update;

-- name: DeleteVanishedPrograms :exec
-- 期間内にあったはずで返ってこないものは、本家から消えた予定。24 時間超は Range で返らないので残す。
DELETE FROM programs WHERE ed_time > sqlc.arg(low)::timestamp AND st_time < sqlc.arg(high)::timestamp
  AND tsrange(st_time, GREATEST(st_time, ed_time), '[]') && tsrange(sqlc.arg(low), sqlc.arg(high), '[]')
  AND ed_time - st_time <= interval '24 hours' AND NOT (pid = ANY(sqlc.arg(pids)::bigint[]));

-- name: DeleteStations :exec
DELETE FROM stations;

-- name: InsertStation :exec
INSERT INTO stations (network_id, service_id, kind, name, remote_key, region_id, region_name, region_order, affiliation, ch_id, logo, logo_digest)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12);

-- name: SupplementChannel :exec
INSERT INTO channels (ch_id, name, iepg_name, ch_number, ch_gid, source, network_id, service_id, region_id, affiliation)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
ON CONFLICT (ch_id) DO UPDATE SET name = EXCLUDED.name, iepg_name = EXCLUDED.iepg_name, ch_number = EXCLUDED.ch_number,
  ch_gid = EXCLUDED.ch_gid, network_id = EXCLUDED.network_id, service_id = EXCLUDED.service_id,
  region_id = EXCLUDED.region_id, affiliation = EXCLUDED.affiliation;

-- name: DeleteBroadcastChannels :execrows
DELETE FROM channels WHERE source = 'broadcast' AND NOT (ch_id = ANY(sqlc.arg(keep)::int[]));

-- name: DeleteAnnictWorks :exec
DELETE FROM annict_works;

-- name: InsertAnnictWork :batchexec
INSERT INTO annict_works (tid, annict_id) VALUES ($1, $2) ON CONFLICT (tid) DO NOTHING;

-- name: AiringAnnictWorks :many
SELECT w.tid, w.annict_id FROM annict_works w WHERE w.tid IN (
  SELECT p.tid FROM programs p WHERE (p.deleted IS NULL OR p.deleted = 0)
    AND p.st_time BETWEEN sqlc.arg(low)::timestamp AND sqlc.arg(high)::timestamp)
ORDER BY w.tid;

-- name: DeleteSlotsOfTitle :exec
DELETE FROM annict_slots WHERE tid = $1;

-- name: DeleteOldSlots :exec
DELETE FROM annict_slots WHERE st_time < sqlc.arg(before)::timestamp;

-- name: InsertSlot :exec
INSERT INTO annict_slots (tid, network_id, service_id, st_time, rebroadcast) VALUES ($1, $2, $3, $4, $5);

-- name: AiringTitles :many
SELECT tid, title, short_title,
  (SELECT count(*) FROM programs n WHERE n.tid = titles.tid AND (n.deleted IS NULL OR n.deleted = 0)
    AND n.st_time BETWEEN sqlc.arg(low)::timestamp AND sqlc.arg(high)::timestamp)::int AS airings,
  (SELECT count(*) FROM annict_slots a WHERE a.tid = titles.tid
    AND a.st_time BETWEEN sqlc.arg(low)::timestamp AND sqlc.arg(high)::timestamp)::int AS annict
FROM titles WHERE tid IN (
  SELECT p.tid FROM programs p WHERE (p.deleted IS NULL OR p.deleted = 0)
    AND p.st_time BETWEEN sqlc.arg(low)::timestamp AND sqlc.arg(high)::timestamp)
ORDER BY tid;

-- name: DeleteEPGSlots :exec
DELETE FROM epg_slots WHERE network_id = $1 AND service_id = $2 AND ed_time > sqlc.arg(low)::timestamp;

-- name: DeleteOldEPGSlots :exec
DELETE FROM epg_slots WHERE st_time < sqlc.arg(before)::timestamp;

-- name: InsertEPGSlot :exec
INSERT INTO epg_slots (tid, network_id, service_id, st_time, ed_time) VALUES ($1, $2, $3, $4, $5);

-- name: UpsertEPGService :exec
INSERT INTO epg_services (network_id, service_id, until) VALUES ($1, $2, $3)
ON CONFLICT (network_id, service_id) DO UPDATE SET until = EXCLUDED.until;

-- name: UpsertChannelLogo :exec
INSERT INTO channel_logos (ch_id, logo_digest, logo) VALUES ($1, $2, $3)
ON CONFLICT (ch_id) DO UPDATE SET logo_digest = EXCLUDED.logo_digest, logo = EXCLUDED.logo;
