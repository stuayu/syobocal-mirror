// Package logos は放送波に局ロゴの無い放送局 (配信・ラジオなど) のロゴを、設定した公開先から取り込む。
package logos

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"slices"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stuayu/syobocal-mirror/internal/db"
	"github.com/stuayu/syobocal-mirror/internal/stations"
	"github.com/stuayu/syobocal-mirror/internal/syobocal"
)

const (
	every = 7 * 24 * time.Hour
	retry = 6 * time.Hour
	limit = 100_000
)

var png = []byte("\x89PNG")

type rule struct {
	Group   string  `json:"group"`
	ChIDs   []int32 `json:"ch_ids"`
	URL     string  `json:"url"`
	Station string  `json:"station"`
}

// Due は取り込む時期かを返す。
func Due(ctx context.Context, q *db.Queries, now time.Time) (bool, error) {
	done, err := syobocal.State(ctx, q, "logos_done")
	at, _ := strconv.ParseInt(done, 10, 64)
	return now.Sub(time.Unix(at, 0)) >= every, err
}

func download(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "bangumi-goyomi")
	res, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK || len(data) > limit || !bytes.HasPrefix(data, png) {
		return nil, fmt.Errorf("ロゴを使えません: %s (HTTP %d, %d bytes)", url, res.StatusCode, len(data))
	}
	return data, nil
}

// Run は設定 path の内容でロゴを取り込み、保存した局の数を返す。取得できないものは前回の内容を残す。
func Run(ctx context.Context, pool *pgxpool.Pool, path string, now time.Time, get func(context.Context, string) ([]byte, error)) (int, error) {
	if get == nil {
		get = download
	}
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	var rules []rule
	if err := json.Unmarshal(raw, &rules); err != nil {
		return 0, fmt.Errorf("%s: %w", path, err)
	}
	q := db.New(pool)
	groups, err1 := q.AllGroups(ctx)
	channels, err2 := q.AllChannels(ctx)
	list, err3 := q.ListStations(ctx)
	if err := errors.Join(err1, err2, err3); err != nil {
		return 0, err
	}
	saved, done := 0, now
	for _, r := range rules {
		var data []byte
		if r.Station != "" {
			for _, s := range list {
				if stations.DisplayName(s.Kind, s.Name) == r.Station && s.LogoDigest != nil {
					if data, err = q.LogoByDigest(ctx, s.LogoDigest); err != nil {
						return saved, err
					}
					break
				}
			}
		} else if data, err = get(ctx, r.URL); err != nil {
			slog.Warn("logos", "error", err)
			done = now.Add(retry - every)
		}
		if data == nil {
			continue
		}
		sum := sha256.Sum256(data)
		digest := hex.EncodeToString(sum[:])[:20]
		group := int32(-1)
		for _, g := range groups {
			if g.Name == r.Group {
				group = g.ChGid
			}
		}
		for _, c := range channels {
			if !slices.Contains(r.ChIDs, c.ChID) && (c.ChGid == nil || *c.ChGid != group) {
				continue
			}
			if err := q.UpsertChannelLogo(ctx, db.UpsertChannelLogoParams{ChID: c.ChID, LogoDigest: digest, Logo: data}); err != nil {
				return saved, err
			}
			saved++
		}
	}
	return saved, errors.Join(syobocal.SetState(ctx, q, "logos_done", done.Unix()), syobocal.SetState(ctx, q, "data_time", now.Unix()))
}
