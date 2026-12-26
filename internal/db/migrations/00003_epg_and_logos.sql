-- +goose Up
CREATE TABLE IF NOT EXISTS epg_slots (
  id bigserial PRIMARY KEY,
  tid integer NOT NULL, network_id integer NOT NULL, service_id integer NOT NULL, st_time timestamp NOT NULL, ed_time timestamp NOT NULL
);
CREATE INDEX IF NOT EXISTS index_epg_slots_on_st_time ON epg_slots (st_time);
CREATE INDEX IF NOT EXISTS index_epg_slots_on_service ON epg_slots (network_id, service_id, st_time);

-- 番組表を取り込めた局と、どの時刻まで分かっているか。
CREATE TABLE IF NOT EXISTS epg_services (
  network_id integer NOT NULL, service_id integer NOT NULL, until timestamp NOT NULL, PRIMARY KEY (network_id, service_id)
);

CREATE TABLE IF NOT EXISTS channel_logos (ch_id integer PRIMARY KEY, logo_digest varchar NOT NULL, logo bytea NOT NULL);
CREATE INDEX IF NOT EXISTS index_channel_logos_on_logo_digest ON channel_logos (logo_digest);
