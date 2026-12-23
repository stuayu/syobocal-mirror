-- 表が既にあれば何もしない。時刻は UTC の timestamp。
-- +goose Up
CREATE EXTENSION IF NOT EXISTS pg_trgm;

CREATE TABLE IF NOT EXISTS titles (
  tid integer PRIMARY KEY,
  title varchar NOT NULL DEFAULT '', short_title varchar NOT NULL DEFAULT '', title_yomi varchar NOT NULL DEFAULT '',
  title_en varchar NOT NULL DEFAULT '', keywords varchar NOT NULL DEFAULT '', first_ch varchar NOT NULL DEFAULT '',
  comment text NOT NULL DEFAULT '', sub_titles text NOT NULL DEFAULT '',
  cat integer, title_flag integer, first_year integer, first_month integer, first_end_year integer, first_end_month integer,
  user_point integer, user_point_rank integer, last_update timestamp
);
CREATE INDEX IF NOT EXISTS index_titles_on_first_year_and_first_month ON titles (first_year, first_month);
CREATE INDEX IF NOT EXISTS index_titles_on_last_update ON titles (last_update);
CREATE INDEX IF NOT EXISTS index_titles_on_title ON titles USING gin (title gin_trgm_ops);
CREATE INDEX IF NOT EXISTS index_titles_on_title_yomi ON titles USING gin (title_yomi gin_trgm_ops);

CREATE TABLE IF NOT EXISTS programs (
  pid bigint PRIMARY KEY,
  tid integer NOT NULL, ch_id integer NOT NULL, st_time timestamp NOT NULL, ed_time timestamp NOT NULL,
  st_offset integer, ep_count integer, flag integer, deleted integer, warn integer, revision integer,
  sub_title text NOT NULL DEFAULT '', prog_comment text NOT NULL DEFAULT '', last_update timestamp
);
CREATE INDEX IF NOT EXISTS index_programs_on_ch_id_and_st_time ON programs (ch_id, st_time);
CREATE INDEX IF NOT EXISTS index_programs_on_last_update ON programs (last_update);
CREATE INDEX IF NOT EXISTS index_programs_on_st_time ON programs (st_time);
CREATE INDEX IF NOT EXISTS index_programs_on_tid_and_ep_count ON programs (tid, ep_count);

CREATE TABLE IF NOT EXISTS channels (
  ch_id integer PRIMARY KEY,
  name varchar NOT NULL DEFAULT '', iepg_name varchar NOT NULL DEFAULT '', url varchar NOT NULL DEFAULT '',
  epg_url varchar NOT NULL DEFAULT '', comment text NOT NULL DEFAULT '', ch_gid integer, ch_number integer,
  last_update timestamp, source varchar NOT NULL DEFAULT 'syobocal', network_id integer, service_id integer,
  region_id varchar, affiliation varchar
);
CREATE INDEX IF NOT EXISTS index_channels_on_network_id_and_service_id ON channels (network_id, service_id);

CREATE TABLE IF NOT EXISTS channel_groups (
  ch_gid integer PRIMARY KEY,
  name varchar NOT NULL DEFAULT '', comment text NOT NULL DEFAULT '', sort_order integer, last_update timestamp
);

CREATE TABLE IF NOT EXISTS stations (
  id bigserial PRIMARY KEY,
  network_id integer NOT NULL, service_id integer NOT NULL, kind varchar NOT NULL, name varchar NOT NULL,
  remote_key integer, region_order integer, ch_id integer, region_id varchar, region_name varchar,
  affiliation varchar, logo_digest varchar, logo bytea
);
CREATE INDEX IF NOT EXISTS index_stations_on_logo_digest ON stations (logo_digest);
CREATE UNIQUE INDEX IF NOT EXISTS index_stations_on_network_id_and_service_id ON stations (network_id, service_id);

CREATE TABLE IF NOT EXISTS annict_works (tid integer PRIMARY KEY, annict_id integer NOT NULL);
CREATE TABLE IF NOT EXISTS annict_slots (
  id bigserial PRIMARY KEY,
  tid integer NOT NULL, network_id integer NOT NULL, service_id integer NOT NULL, st_time timestamp NOT NULL,
  rebroadcast boolean NOT NULL DEFAULT false
);
CREATE INDEX IF NOT EXISTS index_annict_slots_on_st_time ON annict_slots (st_time);
CREATE INDEX IF NOT EXISTS index_annict_slots_on_tid ON annict_slots (tid);

CREATE TABLE IF NOT EXISTS sync_states (key varchar PRIMARY KEY, value text NOT NULL);
