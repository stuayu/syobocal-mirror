// Package epg は EPGStation の番組表から、地方局を含む放送予定を作品に対応づけて取り込む (読み取りのみ)。
// 番組名や概要は保存せず、作品・局・時刻だけを残す。
package epg

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stuayu/syobocal-mirror/internal/db"
	"github.com/stuayu/syobocal-mirror/internal/syobocal"
)

const (
	every = 6 * time.Hour
	retry = time.Hour
	ahead = 8 * 24 * time.Hour
	keep  = 35 * 24 * time.Hour
	anime = 7 // ARIB のジャンル「アニメ・特撮」
)

type program struct {
	Name    string `json:"name"`
	StartAt int64  `json:"startAt"`
	EndAt   int64  `json:"endAt"`
	Genre1  *int   `json:"genre1"`
	Genre2  *int   `json:"genre2"`
	Genre3  *int   `json:"genre3"`
}

type schedule struct {
	Channel struct {
		NetworkID int32 `json:"networkId"`
		ServiceID int32 `json:"serviceId"`
	} `json:"channel"`
	Programs []program `json:"programs"`
}

type service struct{ network, service int32 }

// Due は取り込む時期かを返す。
func Due(ctx context.Context, q *db.Queries, now time.Time) (bool, error) {
	done, err := syobocal.State(ctx, q, "epg_done")
	at, _ := strconv.ParseInt(done, 10, 64)
	return now.Sub(time.Unix(at, 0)) >= every, err
}

func fetch(ctx context.Context, base string, now time.Time) ([]schedule, error) {
	query := url.Values{"startAt": {strconv.FormatInt(now.UnixMilli(), 10)}, "endAt": {strconv.FormatInt(now.Add(ahead).UnixMilli(), 10)},
		"isHalfWidth": {"true"}, "GR": {"true"}, "BS": {"true"}, "CS": {"true"}, "SKY": {"false"}, "BS4K": {"false"}, "CS4K": {"false"}}
	// 版によっては、使わない放送波の指定も必須になっている。
	for i := 1; i <= 40; i++ {
		query.Set("NW"+strconv.Itoa(i), "false")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(base, "/")+"/api/schedules?"+query.Encode(), nil)
	if err != nil {
		return nil, err
	}
	res, err := (&http.Client{Timeout: 3 * time.Minute}).Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("取得できません: %s (HTTP %d)", base, res.StatusCode)
	}
	var list []schedule
	return list, json.NewDecoder(io.LimitReader(res.Body, 256<<20)).Decode(&list)
}

func isAnime(p program) bool {
	return slices.ContainsFunc([]*int{p.Genre1, p.Genre2, p.Genre3}, func(g *int) bool { return g != nil && *g == anime })
}

// Run は各 EPGStation の番組表を取り込み、保存した件数を返す。
// 取得できないホストがあっても残りは取り込み、そのホストだけが受信する局は前回の内容を残す。
func Run(ctx context.Context, pool *pgxpool.Pool, bases []string, now time.Time) (int, error) {
	q := db.New(pool)
	stations, err := q.ListStations(ctx)
	if err != nil {
		return 0, err
	}
	known := map[service]bool{}
	for _, s := range stations {
		known[service{s.NetworkID, s.ServiceID}] = true
	}
	titles, err := q.AiringTitles(ctx, db.AiringTitlesParams{Low: now.Add(-keep).UTC(), High: now.Add(keep).UTC()})
	if err != nil {
		return 0, err
	}
	candidates := make([]Title, len(titles))
	for i, t := range titles {
		candidates[i] = Title{t.Tid, t.Title, t.ShortTitle, t.Airings, t.Annict}
	}
	index := NewIndex(candidates)

	found := map[service]map[int64]db.InsertEPGSlotParams{}
	until := map[service]int64{}
	var failures []error
	for _, base := range bases {
		list, err := fetch(ctx, base, now)
		if err != nil {
			failures = append(failures, err)
			continue
		}
		for _, s := range list {
			id := service{s.Channel.NetworkID, s.Channel.ServiceID}
			if !known[id] || len(s.Programs) == 0 {
				continue
			}
			if found[id] == nil {
				found[id] = map[int64]db.InsertEPGSlotParams{}
			}
			for _, p := range s.Programs {
				until[id] = max(until[id], p.EndAt)
				if !isAnime(p) || p.EndAt <= p.StartAt {
					continue
				}
				if tid, ok := index.Match(p.Name); ok {
					found[id][p.StartAt] = db.InsertEPGSlotParams{Tid: tid, NetworkID: id.network, ServiceID: id.service,
						StTime: time.UnixMilli(p.StartAt).UTC(), EdTime: time.UnixMilli(p.EndAt).UTC()}
				}
			}
		}
	}
	if len(found) == 0 {
		// 応答の無いホストを同期のたびに待たないよう、間を空ける。
		if err := syobocal.SetState(ctx, q, "epg_done", now.Add(retry-every).Unix()); err != nil {
			failures = append(failures, err)
		}
		return 0, errors.Join(append(failures, errors.New("番組表を 1 局も取り込めません"))...)
	}
	for _, err := range failures {
		slog.Warn("epg", "error", err)
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	txq := q.WithTx(tx)
	saved := 0
	for id, slots := range found {
		if err := txq.DeleteEPGSlots(ctx, db.DeleteEPGSlotsParams{NetworkID: id.network, ServiceID: id.service, Low: now.UTC()}); err != nil {
			return 0, err
		}
		for _, slot := range slots {
			// 放送中の分は消して入れ直す。終わった分は前回のものを残す。
			if !slot.EdTime.After(now) {
				continue
			}
			if err := txq.InsertEPGSlot(ctx, slot); err != nil {
				return 0, err
			}
			saved++
		}
		if err := txq.UpsertEPGService(ctx, db.UpsertEPGServiceParams{NetworkID: id.network, ServiceID: id.service, Until: time.UnixMilli(until[id]).UTC()}); err != nil {
			return 0, err
		}
	}
	if err := errors.Join(txq.DeleteOldEPGSlots(ctx, now.Add(-keep).UTC()), syobocal.SetState(ctx, txq, "epg_done", now.Unix()),
		syobocal.SetState(ctx, txq, "data_time", now.Unix())); err != nil {
		return 0, err
	}
	return saved, tx.Commit(ctx)
}
