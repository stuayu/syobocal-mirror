-- name: GetState :one
SELECT value FROM sync_states WHERE key = $1;

-- name: GetTitle :one
SELECT * FROM titles WHERE tid = $1;

-- name: TitlesByIDs :many
SELECT * FROM titles WHERE tid = ANY(sqlc.arg(tids)::int[]);

-- name: TitleIndex :many
SELECT tid, title, short_title, title_yomi, first_year, last_update FROM titles ORDER BY tid;

-- name: TitleChunks :many
SELECT (tid / sqlc.arg(size)::int)::int AS chunk, count(*) AS count, max(last_update)::timestamp AS last_update
FROM titles GROUP BY 1 ORDER BY 1;

-- name: SummariesByRange :many
SELECT tid, title, title_yomi, cat, first_year, first_month, last_update FROM titles
WHERE tid >= sqlc.arg(low)::int AND tid < sqlc.arg(high)::int ORDER BY tid;

-- name: SummariesBySeason :many
SELECT tid, title, title_yomi, cat, first_year, first_month, last_update FROM titles
WHERE first_year = sqlc.arg(year)::int AND first_month BETWEEN sqlc.arg(low)::int AND sqlc.arg(high)::int ORDER BY tid;

-- name: SummariesByUpdate :many
SELECT tid, title, title_yomi, cat, first_year, first_month, last_update FROM titles
WHERE last_update BETWEEN sqlc.arg(low)::timestamp AND sqlc.arg(high)::timestamp ORDER BY tid;

-- name: Seasons :many
SELECT first_year::int AS year, ((first_month - 1) / 3 + 1)::int AS season, count(*) AS count FROM titles
WHERE first_year IS NOT NULL AND first_month BETWEEN 1 AND 12 GROUP BY 1, 2 ORDER BY 1 DESC, 2 DESC;

-- name: RelatedCandidates :many
SELECT tid, title, keywords, first_year, first_month FROM titles
WHERE tid <> sqlc.arg(tid)::int AND (
  title LIKE ANY(sqlc.arg(patterns)::text[]) OR string_to_array(keywords, ',') && sqlc.arg(keys)::text[]);

-- name: SearchTitles :many
SELECT tid, title, first_year, first_month FROM titles
WHERE (sqlc.narg(pattern)::text IS NULL OR title ILIKE sqlc.narg(pattern) OR title_yomi ILIKE sqlc.narg(pattern)
       OR short_title ILIKE sqlc.narg(pattern) OR title_en ILIKE sqlc.narg(pattern))
  AND (sqlc.narg(year)::int IS NULL OR (first_year = sqlc.narg(year) AND first_month BETWEEN sqlc.arg(low)::int AND sqlc.arg(high)::int))
ORDER BY first_year DESC NULLS LAST, first_month DESC NULLS LAST, tid DESC
LIMIT sqlc.arg(row_limit)::int OFFSET sqlc.arg(row_offset)::int;

-- name: ProgramsBetween :many
SELECT * FROM programs
WHERE (deleted IS NULL OR deleted = 0) AND st_time >= sqlc.arg(low)::timestamp AND st_time < sqlc.arg(high)::timestamp
  AND (sqlc.narg(ch_id)::int IS NULL OR ch_id = sqlc.narg(ch_id))
ORDER BY st_time, ch_id, pid;

-- name: ProgramsByTitle :many
SELECT * FROM programs WHERE tid = $1 AND (deleted IS NULL OR deleted = 0) ORDER BY st_time, ch_id, pid;

-- name: ProgramsByUpdate :many
SELECT * FROM programs WHERE last_update BETWEEN sqlc.arg(low)::timestamp AND sqlc.arg(high)::timestamp
ORDER BY st_time, ch_id, pid;

-- name: ShortestLengths :many
SELECT tid, min(extract(epoch FROM ed_time - st_time))::float8 AS seconds FROM programs
WHERE (deleted IS NULL OR deleted = 0) AND tid = ANY(sqlc.arg(tids)::int[]) GROUP BY tid;

-- name: BroadcastCounts :many
SELECT ch_id, count(*) AS count FROM programs
WHERE (deleted IS NULL OR deleted = 0) AND st_time >= sqlc.arg(low)::timestamp AND st_time < sqlc.arg(high)::timestamp
GROUP BY ch_id;

-- name: CompatTitles :many
SELECT * FROM titles
WHERE (sqlc.narg(tids)::int[] IS NULL OR tid = ANY(sqlc.narg(tids)::int[]))
  AND (sqlc.narg(pattern)::text IS NULL OR title ILIKE sqlc.narg(pattern) OR short_title ILIKE sqlc.narg(pattern))
  AND (sqlc.narg(updated_from)::timestamp IS NULL OR last_update >= sqlc.narg(updated_from))
  AND (sqlc.narg(updated_to)::timestamp IS NULL OR last_update < sqlc.narg(updated_to))
ORDER BY tid LIMIT sqlc.narg(row_limit)::int;

-- name: CompatPrograms :many
SELECT * FROM programs
WHERE (sqlc.narg(tids)::int[] IS NULL OR tid = ANY(sqlc.narg(tids)::int[]))
  AND (sqlc.narg(ch_ids)::int[] IS NULL OR ch_id = ANY(sqlc.narg(ch_ids)::int[]))
  AND (sqlc.narg(pids)::int[] IS NULL OR pid = ANY(sqlc.narg(pids)::int[]))
  AND (sqlc.narg(counts)::int[] IS NULL OR ep_count = ANY(sqlc.narg(counts)::int[]))
  AND (sqlc.narg(start_from)::timestamp IS NULL OR st_time >= sqlc.narg(start_from))
  AND (sqlc.narg(start_to)::timestamp IS NULL OR st_time < sqlc.narg(start_to))
  AND (sqlc.narg(updated_from)::timestamp IS NULL OR last_update >= sqlc.narg(updated_from))
  AND (sqlc.narg(updated_to)::timestamp IS NULL OR last_update < sqlc.narg(updated_to))
  AND (sqlc.narg(range_from)::timestamp IS NULL OR ed_time > sqlc.narg(range_from))
  AND (sqlc.narg(range_to)::timestamp IS NULL OR st_time < sqlc.narg(range_to))
  -- 上の 2 条件を含む広めの条件。期間の索引を使わせる (逆順の指定でもエラーにしない)。
  AND (sqlc.narg(range_from)::timestamp IS NULL OR sqlc.narg(range_to)::timestamp IS NULL
       OR tsrange(st_time, GREATEST(st_time, ed_time), '[]') && tsrange(LEAST(sqlc.narg(range_from), sqlc.narg(range_to)), GREATEST(sqlc.narg(range_from), sqlc.narg(range_to)), '[]'))
ORDER BY st_time, pid LIMIT 5000;

-- name: CompatChannels :many
SELECT * FROM channels
WHERE (sqlc.narg(ids)::int[] IS NULL OR ch_id = ANY(sqlc.narg(ids)::int[]))
  AND (sqlc.narg(updated_from)::timestamp IS NULL OR last_update >= sqlc.narg(updated_from))
  AND (sqlc.narg(updated_to)::timestamp IS NULL OR last_update < sqlc.narg(updated_to))
ORDER BY ch_id;

-- name: CompatGroups :many
SELECT * FROM channel_groups
WHERE (sqlc.narg(ids)::int[] IS NULL OR ch_gid = ANY(sqlc.narg(ids)::int[]))
  AND (sqlc.narg(updated_from)::timestamp IS NULL OR last_update >= sqlc.narg(updated_from))
  AND (sqlc.narg(updated_to)::timestamp IS NULL OR last_update < sqlc.narg(updated_to))
ORDER BY ch_gid;

-- name: AllChannels :many
SELECT * FROM channels ORDER BY ch_id;

-- name: AllGroups :many
SELECT * FROM channel_groups ORDER BY sort_order, ch_gid;

-- name: ListStations :many
SELECT id, network_id, service_id, kind, name, remote_key, region_order, ch_id, region_id, region_name, affiliation, logo_digest
FROM stations ORDER BY kind, region_order, remote_key, service_id;

-- name: LogoByDigest :one
SELECT stations.logo FROM stations WHERE stations.logo_digest = $1
UNION ALL SELECT channel_logos.logo FROM channel_logos WHERE channel_logos.logo_digest = $1 LIMIT 1;

-- name: AnnictID :one
SELECT annict_id FROM annict_works WHERE tid = $1;

-- name: SlotsBetween :many
SELECT * FROM annict_slots WHERE st_time >= sqlc.arg(low)::timestamp AND st_time < sqlc.arg(high)::timestamp ORDER BY st_time, id;

-- name: SlotKeys :many
SELECT DISTINCT tid, network_id, service_id FROM annict_slots;

-- name: EPGSlotsBetween :many
SELECT * FROM epg_slots WHERE st_time >= sqlc.arg(low)::timestamp AND st_time < sqlc.arg(high)::timestamp ORDER BY st_time, id;

-- name: EPGServices :many
SELECT * FROM epg_services;

-- name: ProgramKeysBetween :many
SELECT ch_id, tid, st_time FROM programs
WHERE (deleted IS NULL OR deleted = 0) AND st_time >= sqlc.arg(low)::timestamp AND st_time < sqlc.arg(high)::timestamp;

-- name: ChannelLogos :many
SELECT ch_id, logo_digest FROM channel_logos;
