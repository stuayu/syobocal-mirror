// Package annict は Annict との連携 (作品 ID の対応表と、地方局の放送予定) を扱う。
package annict

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stuayu/syobocal-mirror/internal/db"
	"github.com/stuayu/syobocal-mirror/internal/syobocal"
)

// DefaultARM は公開されている ID 対応表 kawaiioverflow/arm (MIT)。
const DefaultARM = "https://raw.githubusercontent.com/kawaiioverflow/arm/master/arm.json"

const (
	linksEvery = 7 * 24 * time.Hour
	// Minimum より少ない対応表は壊れた応答とみなす。
	Minimum = 1000
)

// Due は前回から間隔が空いたかを返す。
func Due(ctx context.Context, q *db.Queries, key string, every time.Duration) (bool, error) {
	v, err := syobocal.State(ctx, q, key)
	if err != nil || v == "" {
		return err == nil, err
	}
	var at int64
	fmt.Sscan(v, &at)
	return time.Since(time.Unix(at, 0)) >= every, nil
}

// LinksDue は対応表を取り込む時期かを返す。
func LinksDue(ctx context.Context, q *db.Queries) (bool, error) {
	return Due(ctx, q, "annict_done", linksEvery)
}

// FetchARM は対応表を取得する。Annict には接続しない。
func FetchARM(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	res, err := (&http.Client{Timeout: time.Minute}).Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("arm.json: HTTP %d", res.StatusCode)
	}
	return io.ReadAll(io.LimitReader(res.Body, 64<<20))
}

// ImportARM は対応表を入れ替える。壊れた応答で対応表を消さない。
func ImportARM(ctx context.Context, pool *pgxpool.Pool, body []byte, minimum int) (int, error) {
	var entries []map[string]any
	if err := json.Unmarshal(body, &entries); err != nil {
		return 0, fmt.Errorf("arm.json: %w", err)
	}
	seen := map[int32]bool{}
	var rows []db.InsertAnnictWorkParams
	for _, e := range entries {
		tid, ok1 := e["syobocal_tid"].(float64)
		id, ok2 := e["annict_id"].(float64)
		if ok1 && ok2 && !seen[int32(tid)] {
			seen[int32(tid)] = true
			rows = append(rows, db.InsertAnnictWorkParams{Tid: int32(tid), AnnictID: int32(id)})
		}
	}
	if len(rows) < minimum {
		return 0, fmt.Errorf("arm.json: too few entries (%d)", len(rows))
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	q := db.New(tx)
	if err := q.DeleteAnnictWorks(ctx); err != nil {
		return 0, err
	}
	var batchErr error
	q.InsertAnnictWork(ctx, rows).Exec(func(_ int, err error) { batchErr = errors.Join(batchErr, err) })
	now := time.Now().Unix()
	if err := errors.Join(batchErr, syobocal.SetState(ctx, q, "data_time", now), syobocal.SetState(ctx, q, "annict_done", now)); err != nil {
		return 0, err
	}
	return len(rows), tx.Commit(ctx)
}
