package annict

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"slices"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stuayu/syobocal-mirror/internal/db"
	"github.com/stuayu/syobocal-mirror/internal/stations"
	"github.com/stuayu/syobocal-mirror/internal/syobocal"
)

// Annict の放送予定のうち、本家に局の無い地方局の分を取り込む (作品情報の読み取りだけ)。
// API 利用規約により、まとまった形では再提供しない (画面に必要な分だけを返す)。

const (
	endpoint   = "https://api.annict.com/graphql"
	slotsEvery = 12 * time.Hour
	batchSize  = 5
	pages      = 5
	query      = "query($ids: [Int!], $after: String) { searchWorks(annictIds: $ids) { nodes { annictId " +
		"programs(first: 100, after: $after, orderBy: { field: STARTED_AT, direction: DESC }) " +
		"{ pageInfo { hasNextPage endCursor } nodes { startedAt rebroadcast channel { name published } } } } } }"
)

// Page は放送予定の 1 ページ。
type Page struct {
	PageInfo struct {
		HasNextPage bool   `json:"hasNextPage"`
		EndCursor   string `json:"endCursor"`
	} `json:"pageInfo"`
	Nodes []struct {
		StartedAt   time.Time `json:"startedAt"`
		Rebroadcast bool      `json:"rebroadcast"`
		Channel     struct {
			Name      string `json:"name"`
			Published bool   `json:"published"`
		} `json:"channel"`
	} `json:"nodes"`
}

// Work は 1 作品分の応答。
type Work struct {
	AnnictID int32 `json:"annictId"`
	Programs Page  `json:"programs"`
}

// API は作品の放送予定を返す。テストで差し替える。
type API interface {
	Works(ctx context.Context, ids []int32, after string) ([]Work, error)
}

// Client は Annict の GraphQL を間隔を空けて呼ぶ。
type Client struct {
	Token    string
	Interval time.Duration
}

// Works は API の実装。
func (c *Client) Works(ctx context.Context, ids []int32, after string) ([]Work, error) {
	if err := syobocal.SleepContext(ctx, max(c.Interval, time.Second)); err != nil {
		return nil, err
	}
	variables := map[string]any{"ids": ids, "after": nil}
	if after != "" {
		variables["after"] = after
	}
	body, err := json.Marshal(map[string]any{"query": query, "variables": variables})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "bangumi-goyomi")
	res, err := (&http.Client{Timeout: time.Minute}).Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	// エラーの本文は出さない。
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Annict: HTTP %d", res.StatusCode)
	}
	var payload struct {
		Data struct {
			SearchWorks struct {
				Nodes []Work `json:"nodes"`
			} `json:"searchWorks"`
		} `json:"data"`
		Errors []any `json:"errors"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 64<<20)).Decode(&payload); err != nil {
		return nil, err
	}
	if len(payload.Errors) > 0 {
		return nil, errors.New("Annict: query error")
	}
	return payload.Data.SearchWorks.Nodes, nil
}

// SlotsDue は放送予定を取り込む時期かを返す。
func SlotsDue(ctx context.Context, q *db.Queries) (bool, error) {
	return Due(ctx, q, "annict_slots_done", slotsEvery)
}

type service struct{ network, service int32 }

var callSign = regexp.MustCompile(`^([a-z]{2,4})([^a-z].*)$`)

// Names は局名の別の書き方。Annict の「TUFテレビユー福島」は、放送波では「テレビユー福島」や「TUF」のこともある。
func Names(name string) []string {
	full := stations.Normalize(name)
	m := callSign.FindStringSubmatch(full)
	if m == nil {
		return []string{full}
	}
	list := []string{full, m[1], m[1] + "テレビ"}
	// 「テレビ」だけのような短い残りは、別の局と取り違えるので使わない。
	if utf8.RuneCountInString(m[2]) >= 4 {
		list = append(list, m[2])
	}
	return list
}

// localStations は本家に放送局が対応づいていない地方局。
func localStations(ctx context.Context, q *db.Queries) (map[string][]service, error) {
	channels, err1 := q.AllChannels(ctx)
	list, err2 := q.ListStations(ctx)
	if err := errors.Join(err1, err2); err != nil {
		return nil, err
	}
	listed := map[int32]bool{}
	for _, c := range channels {
		if c.Source == "syobocal" {
			listed[c.ChID] = true
		}
	}
	found := map[string][]service{}
	for _, s := range list {
		if s.Kind == "GR" && (s.ChID == nil || !listed[*s.ChID]) {
			name := stations.Normalize(s.Name)
			found[name] = append(found[name], service{s.NetworkID, s.ServiceID})
		}
	}
	return found, nil
}

// rows は新しい順に届くので、期間より古くなるまで次のページを読む。
func rows(ctx context.Context, api API, work Work, tid int32, from, to time.Time, local map[string][]service) ([]db.InsertSlotParams, error) {
	var list []db.InsertSlotParams
	seen := map[db.InsertSlotParams]bool{}
	page := work.Programs
	for range pages {
		for _, node := range page.Nodes {
			at := node.StartedAt.UTC()
			if at.Before(from) || at.After(to) || !node.Channel.Published {
				continue
			}
			var found []service
			for _, name := range Names(node.Channel.Name) {
				for _, s := range local[name] {
					if !slices.Contains(found, s) {
						found = append(found, s)
					}
				}
			}
			for _, s := range found {
				row := db.InsertSlotParams{Tid: tid, NetworkID: s.network, ServiceID: s.service, StTime: at, Rebroadcast: node.Rebroadcast}
				if !seen[row] {
					seen[row] = true
					list = append(list, row)
				}
			}
		}
		n := len(page.Nodes)
		if !page.PageInfo.HasNextPage || n == 0 || !page.Nodes[n-1].StartedAt.After(from) {
			break
		}
		next, err := api.Works(ctx, []int32{work.AnnictID}, page.PageInfo.EndCursor)
		if err != nil {
			return nil, err
		}
		if len(next) == 0 {
			break
		}
		page = next[0].Programs
	}
	return list, nil
}

func replace(ctx context.Context, pool *pgxpool.Pool, tid int32, list []db.InsertSlotParams) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	q := db.New(tx)
	if err := q.DeleteSlotsOfTitle(ctx, tid); err != nil {
		return err
	}
	for _, row := range list {
		if err := q.InsertSlot(ctx, row); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// Run は放送中の作品の地方局の予定を取り込み、保存した件数を返す。
func Run(ctx context.Context, pool *pgxpool.Pool, api API, now time.Time) (int, error) {
	from, to := now.AddDate(0, 0, -7).UTC(), now.AddDate(0, 0, 14).UTC()
	q := db.New(pool)
	local, err := localStations(ctx, q)
	if err != nil {
		return 0, err
	}
	works, err := q.AiringAnnictWorks(ctx, db.AiringAnnictWorksParams{Low: from, High: to})
	if err != nil {
		return 0, err
	}
	byID := map[int32]int32{}
	var ids []int32
	for _, w := range works {
		if _, ok := byID[w.AnnictID]; !ok {
			ids = append(ids, w.AnnictID)
		}
		byID[w.AnnictID] = w.Tid
	}
	saved := 0
	for chunk := range slices.Chunk(ids, batchSize) {
		// 失敗した分は前回の内容を残し、次の組へ進む。
		err := func() error {
			result, err := api.Works(ctx, chunk, "")
			if err != nil {
				return err
			}
			for _, work := range result {
				tid, ok := byID[work.AnnictID]
				if !ok {
					return fmt.Errorf("unexpected work %d", work.AnnictID)
				}
				list, err := rows(ctx, api, work, tid, from, to, local)
				if err != nil {
					return err
				}
				if err := replace(ctx, pool, tid, list); err != nil {
					return err
				}
				saved += len(list)
			}
			return nil
		}()
		if ctx.Err() != nil {
			return saved, ctx.Err()
		}
		if err != nil {
			slog.Error("annict slots", "error", err)
		}
	}
	return saved, errors.Join(q.DeleteOldSlots(ctx, from),
		syobocal.SetState(ctx, q, "annict_slots_done", now.Unix()), syobocal.SetState(ctx, q, "data_time", now.Unix()))
}
